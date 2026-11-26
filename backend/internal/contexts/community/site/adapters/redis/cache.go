package redis

import (
	"context"
	"encoding/json"
	application "gitdaily/api/internal/contexts/community/site/application"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache struct {
	client *redis.Client
	key    string
}

func NewCache(client *redis.Client) *Cache {
	return &Cache{client: client, key: "gitdaily:site:v1:repository"}
}

func (s *Cache) Revision(ctx context.Context) string {
	if s.client == nil {
		return "0"
	}
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	revision, err := s.client.Get(ctx, s.key+":revision").Result()
	if err == redis.Nil {
		return "0"
	}
	if err != nil {
		return ""
	}
	return revision
}

func (s *Cache) Load(ctx context.Context, now time.Time) (application.RepositorySnapshot, string, bool) {
	if s.client == nil {
		return application.RepositorySnapshot{}, "", false
	}
	readCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	data, err := s.client.Get(readCtx, s.key).Bytes()
	if err != nil {
		return application.RepositorySnapshot{}, "", false
	}
	var result repositoryCacheRecord
	if json.Unmarshal(data, &result) != nil || result.Repository != application.RepositoryID || result.HTMLURL != application.RepositoryURL || result.Stars < 0 || result.Stars > 9007199254740991 || result.UpdatedAt.IsZero() || result.UpdatedAt.After(now) || result.Unavailable {
		return application.RepositorySnapshot{}, "", false
	}
	if result.Revision == "" {
		result.Revision = "0"
	}
	return result.snapshot(), result.Revision, true
}

func (s *Cache) Save(ctx context.Context, result application.RepositorySnapshot, revision string) {
	if s.client == nil || revision == "" {
		return
	}
	data, err := json.Marshal(repositoryToCache(result, revision))
	if err != nil {
		return
	}
	writeCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	_ = s.client.Set(writeCtx, s.key, data, 0).Err()
}

func (s *Cache) Invalidate(ctx context.Context) error {
	if s.client == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	return s.client.Incr(ctx, s.key+":revision").Err()
}

type repositoryCacheRecord struct {
	Repository  string    `json:"repository"`
	HTMLURL     string    `json:"htmlUrl"`
	Stars       int64     `json:"stars"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Unavailable bool      `json:"unavailable"`
	Revision    string    `json:"revision"`
}

func repositoryToCache(value application.RepositorySnapshot, revision string) repositoryCacheRecord {
	return repositoryCacheRecord{Repository: value.Repository, HTMLURL: value.HTMLURL, Stars: value.Stars, UpdatedAt: value.UpdatedAt, Unavailable: value.Unavailable, Revision: revision}
}

func (value repositoryCacheRecord) snapshot() application.RepositorySnapshot {
	return application.RepositorySnapshot{Repository: value.Repository, HTMLURL: value.HTMLURL, Stars: value.Stars, UpdatedAt: value.UpdatedAt, Unavailable: value.Unavailable}
}
