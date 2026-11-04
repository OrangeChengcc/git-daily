package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
	"github.com/jackc/pgx/v5"
)

const (
	top100Limit    = 100
	top100PageSize = 20
	top100Interval = 7 * 24 * time.Hour
	// Explicitly include forks and archived repositories in the global public ranking.
	top100Query  = "stars:>0 is:public fork:true"
	top100Source = "github_search_stars_global_v1"
)

type Top100Project struct {
	Project
	Rank int `json:"rank"`
}

type Top100Response struct {
	Projects    []Top100Project `json:"projects"`
	SnapshotID  *int64          `json:"snapshotId"`
	Page        int             `json:"page"`
	PageSize    int             `json:"pageSize"`
	Total       int             `json:"total"`
	Unavailable bool            `json:"unavailable"`
	UpdatedAt   *time.Time      `json:"updatedAt"`
}

type Top100Store interface {
	LatestTop100Snapshot(context.Context) (db.Top100Snapshot, error)
	ExistingTop100GitHubIDs(context.Context, []int64) (map[int64]bool, error)
	ListTop100Entries(context.Context, int64, int) ([]Top100Project, bool, error)
	PublishTop100(context.Context, []int64, time.Time) error
	ImportRepository(context.Context, github.Repository) (bool, error)
	TryTop100SyncLock(context.Context) (func(), bool, error)
	TrySyncLock(context.Context) (func(), bool, error)
	SyncPausedUntil(context.Context) (time.Time, error)
	PauseSync(context.Context, time.Time) error
}

type Top100Client interface {
	SearchRepositories(context.Context, string, int) (github.SearchResult, error)
	GetRepository(context.Context, string) (github.Repository, error)
}

type Top100Service struct {
	store           Top100Store
	github          Top100Client
	cache           ProjectCache
	now             func() time.Time
	requestInterval time.Duration
}

func NewTop100Service(store Top100Store, client Top100Client, cache ProjectCache) *Top100Service {
	return &Top100Service{store: store, github: client, cache: cache, now: time.Now, requestInterval: 300 * time.Millisecond}
}

// Reads never access GitHub or recalculate ranks from the project pool.
func (s *Top100Service) List(ctx context.Context, page int) (Top100Response, error) {
	if page < 1 || page > top100Limit/top100PageSize {
		return Top100Response{}, fmt.Errorf("invalid Top100 page")
	}
	result := Top100Response{Projects: []Top100Project{}, Page: page, PageSize: top100PageSize}
	snapshot, err := s.store.LatestTop100Snapshot(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		result.Page = 1
		result.Unavailable = true
		return result, nil
	}
	if err != nil {
		return result, err
	}
	result.SnapshotID = &snapshot.ID
	result.UpdatedAt = timePointer(snapshot.FetchedAt)
	result.Total = int(snapshot.ProjectCount)
	result.Page = min(page, max(1, (result.Total+top100PageSize-1)/top100PageSize))
	result.Projects, result.Unavailable, err = s.store.ListTop100Entries(ctx, snapshot.ID, result.Page)
	result.Unavailable = result.Unavailable || s.now().Sub(snapshot.FetchedAt.Time) >= top100Interval
	return result, err
}

func (s *Top100Service) Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	page := 1
	values, exists := r.URL.Query()["page"]
	if exists {
		if len(values) != 1 || values[0] == "" || strings.IndexFunc(values[0], func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
			page = 0
		} else {
			page, _ = strconv.Atoi(values[0])
		}
	}
	if page < 1 || page > top100Limit/top100PageSize {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "无效的 Top100 页码"})
		return
	}
	result, err := s.List(r.Context(), page)
	if err != nil {
		slog.Error("read Top100 failed", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Top100 数据暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}

// Sync checks the persisted acquisition time under a shared database lock, so
// restarts and additional instances cannot refresh a current weekly ranking.
func (s *Top100Service) Sync(ctx context.Context, force bool) (syncErr error) {
	defer func() {
		var limited *github.RateLimitError
		if errors.As(syncErr, &limited) {
			pauseCtx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer done()
			syncErr = errors.Join(syncErr, s.store.PauseSync(pauseCtx, limited.RetryAt))
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	release, acquired, err := s.store.TryTop100SyncLock(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		return fmt.Errorf("Top100 synchronization is in progress")
	}
	defer release()
	previous, err := s.store.LatestTop100Snapshot(ctx)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if !force && err == nil && s.now().Sub(previous.FetchedAt.Time) < top100Interval {
		return nil
	}
	paused, err := s.store.SyncPausedUntil(ctx)
	if err != nil {
		return err
	}
	if paused.After(s.now()) {
		return &github.RateLimitError{RetryAt: paused}
	}
	search, err := s.github.SearchRepositories(ctx, top100Query, 1)
	if err != nil {
		return err
	}
	if err := validateTop100(search); err != nil {
		return err
	}
	fetchedAt := s.now()
	githubIDs := make([]int64, 0, top100Limit)
	for _, candidate := range search.Items {
		githubIDs = append(githubIDs, candidate.ID)
	}
	existing, err := s.store.ExistingTop100GitHubIDs(ctx, githubIDs)
	if err != nil {
		return err
	}
	if len(existing) < top100Limit {
		// Only missing metadata needs the import lock; existing projects are
		// maintained by the normal project scheduler independently of rankings.
		metadataRelease, acquired, err := s.store.TrySyncLock(ctx)
		if err != nil {
			return err
		}
		if !acquired {
			return fmt.Errorf("project metadata synchronization is in progress")
		}
		defer metadataRelease()
		existing, err = s.store.ExistingTop100GitHubIDs(ctx, githubIDs)
		if err != nil {
			return err
		}
	}
	imported := false
	defer func() {
		// Even a failed collection may have refreshed some project metadata.
		if imported && s.cache != nil {
			invalidateCtx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer done()
			if err := s.cache.Invalidate(invalidateCtx); err != nil {
				slog.Warn("project cache invalidation failed after Top100 import")
			}
		}
	}()
	for _, candidate := range search.Items {
		if existing[candidate.ID] {
			continue
		}
		timer := time.NewTimer(s.requestInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		repo, err := s.github.GetRepository(ctx, candidate.FullName)
		if err != nil {
			return err
		}
		if repo.ID != candidate.ID || repo.Visibility != "public" || repo.Disabled {
			return fmt.Errorf("Top100 candidate identity or availability changed")
		}
		if _, err := s.store.ImportRepository(ctx, repo); err != nil {
			return err
		}
		imported = true
	}
	if err := s.store.PublishTop100(ctx, githubIDs, fetchedAt); err != nil {
		return err
	}
	slog.Info("GitHub global Top100 published", "projects", len(githubIDs), "fetched_at", fetchedAt)
	return nil
}

func validateTop100(result github.SearchResult) error {
	if result.Incomplete || result.TotalCount < top100Limit || len(result.Items) != top100Limit {
		return fmt.Errorf("GitHub global Top100 is incomplete")
	}
	ids := make(map[int64]bool, top100Limit)
	paths := make(map[string]bool, top100Limit)
	for index, repo := range result.Items {
		path := strings.ToLower(repo.FullName)
		if repo.ID <= 0 || repo.FullName == "" || repo.Stars == nil || *repo.Stars < 0 || ids[repo.ID] || paths[path] ||
			(index > 0 && *repo.Stars > *result.Items[index-1].Stars) {
			return fmt.Errorf("invalid GitHub global Top100 ranking")
		}
		ids[repo.ID], paths[path] = true, true
	}
	return nil
}

func (s *Top100Service) RunScheduler(ctx context.Context) {
	for ctx.Err() == nil {
		err := s.Sync(ctx, false)
		delay := time.Hour
		if err != nil {
			slog.Warn("Top100 synchronization incomplete", "error", err)
			delay = 5 * time.Minute
			var limited *github.RateLimitError
			if errors.As(err, &limited) {
				delay = max(delay, time.Until(limited.RetryAt))
			}
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
