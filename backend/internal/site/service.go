// Package site exposes public metadata for GitDaily's own repository.
package site

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"gitdaily/api/internal/github"
)

const (
	RepositoryID    = "OrangeChengcc/git-daily"
	RepositoryURL   = "https://github.com/" + RepositoryID
	refreshInterval = 10 * time.Minute
)

type Service struct {
	source            RepositorySource
	cache             RepositoryCache
	mu                sync.Mutex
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

// Serialize refreshes and retain a snapshot in both Redis and memory. The
// snapshot does not expire in Redis: UpdatedAt governs freshness, while old
// data remains available through an upstream outage or an application restart.
func (s *Service) Get(ctx context.Context) (RepositorySnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return RepositorySnapshot{}, err
	}
	now := s.now().UTC()
	localRevision := s.localRevision.Load()
	revision := "0"
	if s.cache != nil {
		revision = s.cache.Revision(ctx)
	}
	if s.fresh(now, revision) {
		return *s.last, nil
	}
	if now.Before(s.retryAt) {
		return s.fallback()
	}
	if cached, cachedRevision, ok := s.readCache(ctx, now); ok && (s.last == nil || cached.UpdatedAt.After(s.last.UpdatedAt)) {
		s.last = &cached
		s.lastRevision = cachedRevision
	}
	if s.fresh(now, revision) {
		return *s.last, nil
	}

	fetchCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	repo, err := s.source.GetRepository(fetchCtx, RepositoryID)
	if err == nil && repo.Stars != nil && *repo.Stars >= 0 && *repo.Stars <= 9007199254740991 {
		result := RepositorySnapshot{Repository: RepositoryID, HTMLURL: RepositoryURL, Stars: *repo.Stars, UpdatedAt: s.now().UTC()}
		s.last = &result
		s.lastRevision = revision
		s.lastLocalRevision = localRevision
		s.retryAt = time.Time{}
		if s.cache != nil {
			s.cache.Save(ctx, result, revision)
		}
		return result, nil
	}
	// A failed refresh must not turn every page view into another GitHub call.
	s.retryAt = s.now().Add(time.Minute)
	var limited *github.RateLimitError
	if errors.As(err, &limited) && limited.RetryAt.After(s.retryAt) {
		s.retryAt = limited.RetryAt
	}
	return s.fallback()
}

func (s *Service) fresh(now time.Time, revision string) bool {
	return s.lastLocalRevision == s.localRevision.Load() && s.last != nil && (revision == "" || s.lastRevision == revision) && !now.Before(s.last.UpdatedAt) && now.Sub(s.last.UpdatedAt) < refreshInterval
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
