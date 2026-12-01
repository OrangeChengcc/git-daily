package synctop100

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
	"gitdaily/api/internal/contexts/discovery/application/listtop100"
	"gitdaily/api/internal/shared/github"
)

const top100Query = "stars:>0 is:public fork:true"

type Store interface {
	listtop100.Store
	ExistingTop100Projects(context.Context, []int64) (map[int64]string, error)
	TryTop100SyncLock(context.Context) (func(), bool, error)
	TrySyncLock(context.Context) (func(), bool, error)
}

type BoardStore interface {
	Load(context.Context) (listtop100.Board, error)
	Save(context.Context, listtop100.Board) error
}

type Client interface {
	SearchRepositories(context.Context, string, int) (github.SearchResult, error)
	GetRepository(context.Context, string) (github.Repository, error)
}

type ProjectImporter interface {
	Execute(context.Context, github.Repository) (catalogapi.ImportResult, error)
}

type ProjectCache interface{ Invalidate(context.Context) error }

type UseCase struct {
	query           *listtop100.Handler
	pause           github.SyncPause
	store           Store
	importer        ProjectImporter
	boards          BoardStore
	github          Client
	cache           ProjectCache
	now             func() time.Time
	requestInterval time.Duration
}

func New(store Store, importer ProjectImporter, client Client, boards BoardStore, cache ProjectCache) *UseCase {
	return &UseCase{
		query: listtop100.New(store, boards), pause: &github.Pause{}, store: store, importer: importer,
		boards: boards, github: client, cache: cache, now: time.Now, requestInterval: 300 * time.Millisecond,
	}
}

// ConfigureTiming sets the clock and request pacing before starting the service.
func (u *UseCase) ConfigureTiming(now func() time.Time, requestInterval time.Duration) {
	if now != nil {
		u.now = now
		u.query.ConfigureTiming(now)
	}
	u.requestInterval = requestInterval
}

func (u *UseCase) Query() *listtop100.Handler { return u.query }

// Sync checks the Redis acquisition time under a shared database lock, so
// restarts and additional instances cannot refresh a current weekly ranking.
func (u *UseCase) Sync(ctx context.Context, force bool) (syncErr error) {
	defer func() {
		var limited *github.RateLimitError
		if errors.As(syncErr, &limited) {
			u.pause.Extend(limited.RetryAt)
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	release, acquired, err := u.store.TryTop100SyncLock(ctx)
	if err != nil {
		return err
	}
	if !acquired {
		return fmt.Errorf("Top100 synchronization is in progress")
	}
	defer release()
	previous, err := u.boards.Load(ctx)
	if err != nil && !errors.Is(err, listtop100.ErrNotFound) && !errors.Is(err, listtop100.ErrInvalidBoard) {
		return err
	}
	if !force && err == nil && u.now().Sub(previous.FetchedAt) < listtop100.RefreshInterval {
		return nil
	}
	paused := u.pause.Until()
	if paused.After(u.now()) {
		return &github.RateLimitError{RetryAt: paused}
	}
	search, err := u.github.SearchRepositories(ctx, top100Query, 1)
	if err != nil {
		return err
	}
	if err := validateTop100(search); err != nil {
		return err
	}
	fetchedAt := u.now()
	githubIDs := make([]int64, 0, listtop100.BoardSize)
	for _, candidate := range search.Items {
		githubIDs = append(githubIDs, candidate.ID)
	}
	existing, err := u.store.ExistingTop100Projects(ctx, githubIDs)
	if err != nil {
		return err
	}
	if len(existing) < listtop100.BoardSize {
		// Only missing metadata needs the import lock; existing projects are
		// maintained by the normal project scheduler independently of rankings.
		metadataRelease, acquired, err := u.store.TrySyncLock(ctx)
		if err != nil {
			return err
		}
		if !acquired {
			return fmt.Errorf("project metadata synchronization is in progress")
		}
		defer metadataRelease()
		existing, err = u.store.ExistingTop100Projects(ctx, githubIDs)
		if err != nil {
			return err
		}
	}
	imported := false
	defer func() {
		// Even a failed collection may have refreshed some project metadata.
		if imported && u.cache != nil {
			invalidateCtx, done := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
			defer done()
			if err := u.cache.Invalidate(invalidateCtx); err != nil {
				slog.Warn("project cache invalidation failed after Top100 import")
			}
		}
	}()
	for _, candidate := range search.Items {
		if existing[candidate.ID] != "" {
			continue
		}
		timer := time.NewTimer(u.requestInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
		if paused := u.pause.Until(); paused.After(u.now()) {
			return &github.RateLimitError{RetryAt: paused}
		}
		repo, err := u.github.GetRepository(ctx, candidate.FullName)
		if err != nil {
			return err
		}
		if repo.ID != candidate.ID || !github.Visibility(repo.Visibility).IsPublic() || repo.Disabled {
			return fmt.Errorf("Top100 candidate identity or availability changed")
		}
		if _, err := u.importer.Execute(ctx, repo); err != nil {
			return err
		}
		imported = true
	}
	// Resolve stable application IDs after imports, including renamed repositories.
	existing, err = u.store.ExistingTop100Projects(ctx, githubIDs)
	if err != nil {
		return err
	}
	board := listtop100.Board{FetchedAt: fetchedAt, ProjectIDs: make([]string, 0, listtop100.BoardSize)}
	for _, githubID := range githubIDs {
		id := existing[githubID]
		if id == "" {
			return fmt.Errorf("Top100 project metadata is incomplete")
		}
		board.ProjectIDs = append(board.ProjectIDs, id)
	}
	if err := u.boards.Save(ctx, board); err != nil {
		return err
	}

	slog.Info("GitHub global Top100 published", "projects", len(githubIDs), "fetched_at", fetchedAt)
	return nil
}

func (u *UseCase) UsePause(pause github.SyncPause) {
	if pause != nil {
		u.pause = pause
	}
}

func validateTop100(result github.SearchResult) error {
	if result.Incomplete || result.TotalCount < listtop100.BoardSize || len(result.Items) != listtop100.BoardSize {
		return fmt.Errorf("GitHub global Top100 is incomplete")
	}
	ids := make(map[int64]bool, listtop100.BoardSize)
	paths := make(map[string]bool, listtop100.BoardSize)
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
