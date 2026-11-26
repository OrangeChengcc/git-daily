// Package site exposes public metadata for GitDaily's own repository.
package application

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"gitdaily/api/internal/contracts/github"
)

const (
	RepositoryID    = "OrangeChengcc/git-daily"
	RepositoryURL   = "https://github.com/" + RepositoryID
	RefreshInterval = 10 * time.Minute
)

type Service struct {
	source            RepositorySource
	cache             RepositoryCache
	mu                sync.Mutex
	refreshing        chan struct{}
	last              *RepositorySnapshot
	lastRevision      string
	localRevision     atomic.Uint64
	lastLocalRevision uint64
	retryAt           time.Time
	now               func() time.Time
}

func NewService(source RepositorySource, cache RepositoryCache) *Service {
	return &Service{source: source, cache: cache, now: time.Now}
}

// WithClock selects a clock before serving requests.
func (s *Service) WithClock(now func() time.Time) *Service {
	s.now = now
	return s
}

// Get checks the shared revision without holding the state mutex. Only one
// caller refreshes a stale snapshot; waiting callers can cancel independently.
func (s *Service) Get(ctx context.Context) (RepositorySnapshot, error) {
	for {
		if err := ctx.Err(); err != nil {
			return RepositorySnapshot{}, err
		}
		localRevision := s.localRevision.Load()
		revision := "0"
		if s.cache != nil {
			revision = s.cache.Revision(ctx)
		}
		if err := ctx.Err(); err != nil {
			return RepositorySnapshot{}, err
		}
		now := s.now().UTC()
		s.mu.Lock()
		if s.fresh(now, revision) {
			result := *s.last
			s.mu.Unlock()
			return result, nil
		}
		if now.Before(s.retryAt) {
			result, err := s.fallback()
			s.mu.Unlock()
			return result, err
		}
		if pending := s.refreshing; pending != nil {
			s.mu.Unlock()
			select {
			case <-ctx.Done():
				return RepositorySnapshot{}, ctx.Err()
			case <-pending:
				continue
			}
		}
		s.refreshing = make(chan struct{})
		s.mu.Unlock()
		return s.refresh(ctx, now, revision, localRevision)
	}
}

// Redis and GitHub I/O never hold mu. Keep the refresh slot until the shared
// snapshot has been saved, so concurrent cold reads also share that write.
func (s *Service) refresh(ctx context.Context, now time.Time, revision string, localRevision uint64) (RepositorySnapshot, error) {
	defer func() {
		s.mu.Lock()
		close(s.refreshing)
		s.refreshing = nil
		s.mu.Unlock()
	}()
	cached, cachedRevision, ok := s.readCache(ctx, now)
	s.mu.Lock()
	if ok && (s.last == nil || cached.UpdatedAt.After(s.last.UpdatedAt)) {
		s.last = &cached
		s.lastRevision = cachedRevision
	}
	if s.fresh(now, revision) {
		result := *s.last
		s.mu.Unlock()
		return result, nil
	}
	s.mu.Unlock()

	fetchCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	repo, err := s.source.GetRepository(fetchCtx, RepositoryID)
	if ctx.Err() != nil {
		// A disconnected refresh leader must not put other readers in cooldown.
		return RepositorySnapshot{}, ctx.Err()
	}
	if err == nil && repo.Stars != nil && *repo.Stars >= 0 && *repo.Stars <= 9007199254740991 {
		result := RepositorySnapshot{Repository: RepositoryID, HTMLURL: RepositoryURL, Stars: *repo.Stars, UpdatedAt: s.now().UTC()}
		s.mu.Lock()
		s.last = &result
		s.lastRevision = revision
		s.lastLocalRevision = localRevision
		s.retryAt = time.Time{}
		s.mu.Unlock()
		if s.cache != nil {
			s.cache.Save(ctx, result, revision)
		}
		return result, nil
	}
	// A failed refresh must not turn every page view into another GitHub call.
	s.mu.Lock()
	defer s.mu.Unlock()
	s.retryAt = s.now().Add(time.Minute)
	var limited *github.RateLimitError
	if errors.As(err, &limited) && limited.RetryAt.After(s.retryAt) {
		s.retryAt = limited.RetryAt
	}
	return s.fallback()
}

func (s *Service) fresh(now time.Time, revision string) bool {
	return s.lastLocalRevision == s.localRevision.Load() && s.last != nil && (revision == "" || s.lastRevision == revision) && !now.Before(s.last.UpdatedAt) && now.Sub(s.last.UpdatedAt) < RefreshInterval
}

// Keep the last good snapshot. Only its revision becomes stale, including in
// other processes, so an upstream outage can still return the previous count.
func (s *Service) Invalidate(ctx context.Context) error {
	s.localRevision.Add(1)
	if s.cache == nil {
		return nil
	}
	return s.cache.Invalidate(ctx)
}

func (s *Service) fallback() (RepositorySnapshot, error) {
	if s.last == nil {
		return RepositorySnapshot{}, errors.New("site repository unavailable")
	}
	result := *s.last
	result.Unavailable = true
	return result, nil
}

func (s *Service) readCache(ctx context.Context, now time.Time) (RepositorySnapshot, string, bool) {
	if s.cache == nil {
		return RepositorySnapshot{}, "", false
	}
	return s.cache.Load(ctx, now)
}
