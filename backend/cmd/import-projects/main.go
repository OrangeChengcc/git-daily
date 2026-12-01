package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"gitdaily/api/internal/adapters/outbound/githubapi"
	"gitdaily/api/internal/config"
	projectsdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	projectscache "gitdaily/api/internal/contexts/catalog/adapters/outbound/redis"
	"gitdaily/api/internal/contexts/catalog/application/importproject"
	"gitdaily/api/internal/platform/postgres"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	redisplatform "gitdaily/api/internal/platform/redis"
)

func main() {
	if err := run(); err != nil {
		slog.Error("project import incomplete", "error", err)
		os.Exit(1)
	}
}

type summary struct {
	Query      string    `json:"query"`
	Discovered int       `json:"discovered"`
	Inserted   int       `json:"inserted"`
	Updated    int       `json:"updated"`
	Skipped    int       `json:"skipped"`
	Failed     []string  `json:"failed"`
	FinishedAt time.Time `json:"finished_at"`
}

func run() error {
	limit := flag.Int("limit", 1000, "maximum repositories (1-10000); larger selections split searches by stars")
	query := flag.String("query", "stars:>=10000 fork:false is:public", "GitHub repository search, sorted by stars descending")
	checkpoint := flag.String("checkpoint", ".local/import-high-stars", "resumable search and selected metadata directory")
	skipExisting := flag.Bool("skip-existing", false, "reuse existing complete metadata without requesting repository details")
	workers := flag.Int("workers", 2, "concurrent detail fetches (1-4)")
	interval := flag.Duration("request-interval", 300*time.Millisecond, "minimum interval between GitHub requests")
	flag.Parse()
	if *limit < 1 || *limit > 10000 || *workers < 1 || *workers > 4 || *interval < 250*time.Millisecond {
		return fmt.Errorf("invalid limit, workers or request interval")
	}
	if err := validateLargeSearchQuery(*query, *limit); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 90*time.Minute)
	defer cancel()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.GitHubToken == "" {
		return fmt.Errorf("configure GITHUB_TOKEN before bulk importing full repository details")
	}
	if err := os.MkdirAll(filepath.Join(*checkpoint, "details"), 0700); err != nil {
		return err
	}
	manifest := filepath.Join(*checkpoint, "query.json")
	var previousQuery string
	if err := readJSON(manifest, &previousQuery); err == nil {
		if previousQuery != *query {
			return fmt.Errorf("checkpoint belongs to another query; use a new checkpoint directory")
		}
	} else if !os.IsNotExist(err) {
		return err
	} else if err := writeJSON(manifest, *query); err != nil {
		return err
	}
	pool, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer postgres.Close(pool)
	store := projectsdb.NewRepository(pool, projecttasksdb.NewStore)
	store.ConfigureCheckInterval(cfg.ProjectCheckInterval)
	importer := importproject.New(store)
	release, acquired, err := store.TrySyncLock(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		return fmt.Errorf("another sync/import is running; retry after it finishes")
	}
	defer release()
	client := githubapi.NewClient(cfg.GitHubAPIURL, cfg.GitHubToken)
	pace := time.NewTicker(*interval)
	defer pace.Stop()
	searchPace := time.NewTicker(4 * time.Second)
	defer searchPace.Stop()
	var discovered []githubapi.Repository
	selectionFile := filepath.Join(*checkpoint, fmt.Sprintf("selection-%d.json", *limit))
	if err := readJSON(selectionFile, &discovered); os.IsNotExist(err) {
		discovered, err = discoverRepositories(ctx, *query, *limit, func(ctx context.Context, q string, page int) (githubapi.SearchResult, error) {
			key := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s/page/%d", q, page))))
			path := filepath.Join(*checkpoint, "search-"+key+".json")
			var response githubapi.SearchResult
			if err := readJSON(path, &response); err == nil {
				return response, nil
			} else if !os.IsNotExist(err) {
				return response, err
			}
			slog.Info("fetch repository search page", "query", q, "page", page)
			response, err := retry(ctx, searchPace.C, func() (githubapi.SearchResult, error) { return client.SearchRepositories(ctx, q, page) })
			if err != nil {
				return response, err
			}
			return response, writeJSON(path, response)
		})
		if err != nil {
			return err
		}
		if len(discovered) != *limit {
			return fmt.Errorf("expected %d repositories, discovered %d", *limit, len(discovered))
		}
		if err := writeJSON(selectionFile, discovered); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	if len(discovered) != *limit {
		return fmt.Errorf("cached selection has %d entries, expected %d", len(discovered), *limit)
	}
	selectionIDs := map[int64]bool{}
	for _, repo := range discovered {
		if repo.ID <= 0 || selectionIDs[repo.ID] || repo.Stars == nil {
			return fmt.Errorf("invalid or duplicate repository in selection")
		}
		selectionIDs[repo.ID] = true
	}
	existing := map[int64]bool{}
	if *skipExisting {
		rows, err := pool.WithContext(ctx).Raw("SELECT github_id FROM projects WHERE github_id IS NOT NULL AND synced_at IS NOT NULL AND stars IS NOT NULL AND subscribers_count IS NOT NULL AND NOT sync_failed").Rows()
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			existing[id] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}

	redis := redisplatform.NewClient(cfg.RedisAddr, cfg.RedisPassword)
	defer redis.Close()
	cache := projectscache.NewCache(redis, cfg.CacheTTL)
	// Always invalidate after partial progress, including cancellation.
	defer func() {
		cacheCtx, done := context.WithTimeout(context.Background(), 2*time.Second)
		defer done()
		if err := cache.Invalidate(cacheCtx); err != nil {
			slog.Warn("cache invalidation failed; old lists expire by TTL")
		}
	}()
	type result struct {
		path     string
		inserted bool
		skipped  bool
		err      error
	}
	jobs := make(chan githubapi.Repository)
	results := make(chan result, *workers)
	var group sync.WaitGroup
	for range *workers {
		group.Go(func() {
			for candidate := range jobs {
				if existing[candidate.ID] {
					results <- result{path: candidate.FullName, skipped: true}
					continue
				}
				file := filepath.Join(*checkpoint, "details", fmt.Sprintf("%d.json", candidate.ID))
				var repo githubapi.Repository
				err := readJSON(file, &repo)
				if os.IsNotExist(err) {
					repo, err = retry(ctx, pace.C, func() (githubapi.Repository, error) { return client.GetRepositoryByID(ctx, candidate.ID) })
					if err == nil {
						err = writeJSON(file, repo)
					}
				}
				if err == nil && repo.ID != candidate.ID {
					err = fmt.Errorf("repository GitHub ID changed since discovery")
				}
				var inserted bool
				if err == nil {
					var imported importproject.Result
					imported, err = importer.Execute(ctx, repo)
					inserted = imported.Inserted
				}
				results <- result{path: candidate.FullName, inserted: inserted, err: err}
			}
		})
	}
	go func() {
		defer close(jobs)
		for _, repo := range discovered {
			select {
			case jobs <- repo:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() { group.Wait(); close(results) }()
	report := summary{Query: *query, Discovered: len(discovered), Failed: []string{}}
	completed := 0
	for result := range results {
		completed++
		if result.err != nil {
			report.Failed = append(report.Failed, result.path)
			slog.Warn("repository import failed", "repository", result.path, "error", result.err)
		} else if result.skipped {
			report.Skipped++
		} else if result.inserted {
			report.Inserted++
		} else {
			report.Updated++
		}
		if completed%25 == 0 || completed == len(discovered) {
			slog.Info("repository import progress", "completed", completed, "total", len(discovered), "inserted", report.Inserted, "updated", report.Updated, "skipped", report.Skipped, "failed", len(report.Failed))
			if err := cache.Invalidate(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("project cache invalidation failed")
			}
		}
	}
	report.FinishedAt = time.Now().UTC()
	if err := writeJSON(filepath.Join(*checkpoint, "summary.json"), report); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if len(report.Failed) > 0 {
		return fmt.Errorf("%d repositories failed; rerun with the same checkpoint to retry", len(report.Failed))
	}
	slog.Info("repository import finished", "discovered", report.Discovered, "inserted", report.Inserted, "updated", report.Updated, "skipped", report.Skipped)
	return nil
}

func retry[T any](ctx context.Context, pace <-chan time.Time, call func() (T, error)) (T, error) {
	var zero T
	for attempt := 0; attempt < 4; attempt++ {
		select {
		case <-ctx.Done():
			return zero, ctx.Err()
		case <-pace:
		}
		value, err := call()
		if err == nil {
			return value, nil
		}
		if attempt == 3 {
			return zero, err
		}
		delay := time.Duration(1<<attempt) * time.Second
		var limited *githubapi.RateLimitError
		if errors.As(err, &limited) {
			delay = max(delay, time.Until(limited.RetryAt), time.Duration(1<<attempt)*time.Minute)
			slog.Warn("GitHub rate limit; waiting before retry", "delay", delay.Round(time.Second))
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return zero, ctx.Err()
		case <-timer.C:
		}
	}
	return zero, fmt.Errorf("GitHub retries exhausted")
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return githubapi.DecodeCheckpoint(data, target)
}

func writeJSON(path string, value any) error {
	data, err := githubapi.EncodeCheckpoint(value)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
