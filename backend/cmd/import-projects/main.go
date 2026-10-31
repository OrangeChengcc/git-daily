package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"gitdaily/api/internal/config"
	"gitdaily/api/internal/github"
	"gitdaily/api/internal/platform/postgres"
	redisplatform "gitdaily/api/internal/platform/redis"
	"gitdaily/api/internal/projects"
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
	Failed     []string  `json:"failed"`
	FinishedAt time.Time `json:"finished_at"`
}

func run() error {
	limit := flag.Int("limit", 1000, "maximum repositories, up to GitHub's 1000-result search limit")
	query := flag.String("query", "stars:>=10000 fork:false is:public", "GitHub repository search, sorted by stars descending")
	category := flag.String("category", "未分类", "category for new projects; existing categories are preserved")
	checkpoint := flag.String("checkpoint", ".local/import-high-stars", "resumable search and selected metadata directory")
	workers := flag.Int("workers", 2, "concurrent detail fetches (1-4)")
	interval := flag.Duration("request-interval", 300*time.Millisecond, "minimum interval between GitHub requests")
	flag.Parse()
	if *limit < 1 || *limit > 1000 || *workers < 1 || *workers > 4 || *interval < 250*time.Millisecond || *category == "" {
		return fmt.Errorf("invalid limit, workers, category or request interval")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.GitHubToken == "" {
		return fmt.Errorf("configure GITHUB_TOKEN or GITHUB_TOKEN_FILE before bulk importing full repository details")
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
	defer pool.Close()
	store := projects.NewRepository(pool)
	release, acquired, err := store.TrySyncLock(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		return fmt.Errorf("another sync/import is running; retry after it finishes")
	}
	defer release()
	client := github.NewClient(cfg.GitHubAPIURL, cfg.GitHubToken)
	pace := time.NewTicker(*interval)
	defer pace.Stop()
	var discovered []github.Repository
	seen := make(map[int64]bool)
	for page := 1; page <= 10 && len(discovered) < *limit; page++ {
		path := filepath.Join(*checkpoint, fmt.Sprintf("search-page-%02d.json", page))
		var result github.SearchResult
		if err := readJSON(path, &result); err != nil {
			if !os.IsNotExist(err) {
				return err
			}
			result, err = retry(ctx, pace.C, func() (github.SearchResult, error) { return client.SearchRepositories(ctx, *query, page) })
			if err != nil {
				return err
			}
			if err := writeJSON(path, result); err != nil {
				return err
			}
		}
		if result.Incomplete {
			return fmt.Errorf("incomplete cached search page %d", page)
		}
		for _, repo := range result.Items {
			if repo.ID <= 0 || repo.FullName == "" {
				return fmt.Errorf("invalid cached search repository")
			}
			if !seen[repo.ID] && len(discovered) < *limit {
				seen[repo.ID] = true
				discovered = append(discovered, repo)
			}
		}
		slog.Info("repository search page ready", "page", page, "unique_repositories", len(discovered))
		if len(result.Items) < 100 {
			break
		}
	}
	if err := store.EnsureImportCategory(ctx, *category); err != nil {
		return err
	}
	redis := redisplatform.NewClient(cfg.RedisAddr, cfg.RedisPassword)
	defer redis.Close()
	cache := projects.NewCache(redis, cfg.CacheTTL)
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
		err      error
	}
	jobs := make(chan github.Repository)
	results := make(chan result, *workers)
	var group sync.WaitGroup
	for range *workers {
		group.Go(func() {
			for candidate := range jobs {
				file := filepath.Join(*checkpoint, "details", fmt.Sprintf("%d.json", candidate.ID))
				var repo github.Repository
				err := readJSON(file, &repo)
				if os.IsNotExist(err) {
					repo, err = retry(ctx, pace.C, func() (github.Repository, error) { return client.GetRepository(ctx, candidate.FullName) })
					if err == nil {
						err = writeJSON(file, repo)
					}
				}
				if err == nil && repo.ID != candidate.ID {
					err = fmt.Errorf("repository GitHub ID changed since discovery")
				}
				var inserted bool
				if err == nil {
					inserted, err = store.ImportRepository(ctx, repo, *category)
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
		} else if result.inserted {
			report.Inserted++
		} else {
			report.Updated++
		}
		if completed%25 == 0 || completed == len(discovered) {
			slog.Info("repository import progress", "completed", completed, "total", len(discovered), "inserted", report.Inserted, "updated", report.Updated, "failed", len(report.Failed))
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
	slog.Info("repository import finished", "discovered", report.Discovered, "inserted", report.Inserted, "updated", report.Updated)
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
		var limited *github.RateLimitError
		if errors.As(err, &limited) {
			delay = max(delay, time.Until(limited.RetryAt))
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
	return json.Unmarshal(data, target)
}

func writeJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".tmp", data, 0600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
