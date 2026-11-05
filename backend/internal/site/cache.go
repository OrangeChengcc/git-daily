package site

import (
	"context"
	"encoding/json"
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

type repositorySnapshot struct {
	RepositoryResponse
	Revision string `json:"revision"`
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

func (s *Cache) Load(ctx context.Context, now time.Time) (RepositoryResponse, string, bool) {
	if s.client == nil {
		return RepositoryResponse{}, "", false
	}
	readCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	data, err := s.client.Get(readCtx, s.key).Bytes()
	if err != nil {
		return RepositoryResponse{}, "", false
	}
	var result repositorySnapshot
	if json.Unmarshal(data, &result) != nil || result.Repository != RepositoryID || result.HTMLURL != RepositoryURL || result.Stars < 0 || result.Stars > 9007199254740991 || result.UpdatedAt.IsZero() || result.UpdatedAt.After(now) || result.Unavailable {
		return RepositoryResponse{}, "", false
	}
	if result.Revision == "" {
		result.Revision = "0"
	}
	return result.RepositoryResponse, result.Revision, true
}

func (s *Cache) Save(ctx context.Context, result RepositoryResponse, revision string) {
	if s.client == nil || revision == "" {
		return
	}
	data, err := json.Marshal(repositorySnapshot{RepositoryResponse: result, Revision: revision})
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
