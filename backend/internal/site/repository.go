// Package site exposes public metadata for GitDaily's own repository.
package site

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"gitdaily/api/internal/github"
	"github.com/redis/go-redis/v9"
)

const (
	RepositoryID    = "OrangeChengcc/git-daily"
	RepositoryURL   = "https://github.com/" + RepositoryID
	refreshInterval = 10 * time.Minute
)

type RepositorySource interface {
	GetRepository(context.Context, string) (github.Repository, error)
}

type RepositoryResponse struct {
	Repository  string    `json:"repository"`
	HTMLURL     string    `json:"htmlUrl"`
	Stars       int64     `json:"stars"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Unavailable bool      `json:"unavailable"`
}

type Service struct {
	source            RepositorySource
	redis             *redis.Client
	cacheKey          string
	mu                sync.Mutex
	last              *RepositoryResponse
	lastRevision      string
	localRevision     atomic.Uint64
	lastLocalRevision uint64
	retryAt           time.Time
	now               func() time.Time
}

func NewService(source RepositorySource, redisClient *redis.Client) *Service {
	return &Service{source: source, redis: redisClient, cacheKey: "gitdaily:site:v1:repository", now: time.Now}
}

// Serialize refreshes and retain a snapshot in both Redis and memory. The
// snapshot does not expire in Redis: UpdatedAt governs freshness, while old
// data remains available through an upstream outage or an application restart.
func (s *Service) Get(ctx context.Context) (RepositoryResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return RepositoryResponse{}, err
	}
	now := s.now().UTC()
	localRevision := s.localRevision.Load()
	revision := s.cacheRevision(ctx)
	if s.fresh(now, revision) {
		return *s.last, nil
	}
	if now.Before(s.retryAt) {
		return s.fallback()
	}
	if cached, cachedRevision, ok := s.readCache(ctx); ok && (s.last == nil || cached.UpdatedAt.After(s.last.UpdatedAt)) {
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
		result := RepositoryResponse{Repository: RepositoryID, HTMLURL: RepositoryURL, Stars: *repo.Stars, UpdatedAt: s.now().UTC()}
		s.last = &result
		s.lastRevision = revision
		s.lastLocalRevision = localRevision
		s.retryAt = time.Time{}
		s.writeCache(ctx, result, revision)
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
	if s.redis == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	return s.redis.Incr(ctx, s.cacheKey+":revision").Err()
}

func (s *Service) cacheRevision(ctx context.Context) string {
	if s.redis == nil {
		return "0"
	}
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	revision, err := s.redis.Get(ctx, s.cacheKey+":revision").Result()
	if err == redis.Nil {
		return "0"
	}
	if err != nil {
		return ""
	}
	return revision
}

type repositorySnapshot struct {
	RepositoryResponse
	Revision string `json:"revision"`
}

func (s *Service) fallback() (RepositoryResponse, error) {
	if s.last == nil {
		return RepositoryResponse{}, errors.New("site repository unavailable")
	}
	result := *s.last
	result.Unavailable = true
	return result, nil
}

func (s *Service) Handler(w http.ResponseWriter, r *http.Request) {
	result, err := s.Get(r.Context())
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "GitHub 仓库信息暂时不可用"})
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}

func (s *Service) readCache(ctx context.Context) (RepositoryResponse, string, bool) {
	if s.redis == nil {
		return RepositoryResponse{}, "", false
	}
	readCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	data, err := s.redis.Get(readCtx, s.cacheKey).Bytes()
	if err != nil {
		return RepositoryResponse{}, "", false
	}
	var result repositorySnapshot
	if json.Unmarshal(data, &result) != nil || result.Repository != RepositoryID || result.HTMLURL != RepositoryURL || result.Stars < 0 || result.Stars > 9007199254740991 || result.UpdatedAt.IsZero() || result.UpdatedAt.After(s.now()) || result.Unavailable {
		return RepositoryResponse{}, "", false
	}
	if result.Revision == "" {
		result.Revision = "0"
	}
	return result.RepositoryResponse, result.Revision, true
}

func (s *Service) writeCache(ctx context.Context, result RepositoryResponse, revision string) {
	if s.redis == nil || revision == "" {
		return
	}
	data, err := json.Marshal(repositorySnapshot{RepositoryResponse: result, Revision: revision})
	if err != nil {
		return
	}
	writeCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	_ = s.redis.Set(writeCtx, s.cacheKey, data, 0).Err()
}
