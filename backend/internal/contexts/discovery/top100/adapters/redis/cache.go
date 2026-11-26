package redis

import (
	"context"
	"encoding/json"
	"errors"
	application "gitdaily/api/internal/contexts/discovery/top100/application"
	"time"

	"github.com/redis/go-redis/v9"
)

const boardKey = "gitdaily:top100:v1:current"

type RedisStore struct {
	client *redis.Client
	key    string
}

func NewRedisStore(client *redis.Client) *RedisStore {
	return &RedisStore{client: client, key: boardKey}
}

// WithKey isolates test data from the live board.
func (s *RedisStore) WithKey(key string) *RedisStore {
	return &RedisStore{client: s.client, key: key}
}

type boardRecord struct {
	ProjectIDs []string  `json:"projectIds"`
	FetchedAt  time.Time `json:"fetchedAt"`
}

func (s *RedisStore) Load(ctx context.Context) (application.Board, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	payload, err := s.client.Get(ctx, s.key).Bytes()
	if errors.Is(err, redis.Nil) {
		return application.Board{}, application.ErrNotFound
	}
	if err != nil {
		return application.Board{}, err
	}
	var record boardRecord
	if err := json.Unmarshal(payload, &record); err != nil {
		return application.Board{}, application.ErrInvalidBoard
	}
	board := application.Board{ProjectIDs: record.ProjectIDs, FetchedAt: record.FetchedAt}
	if err := ValidateBoard(board); err != nil {
		return application.Board{}, err
	}
	return board, nil
}

func (s *RedisStore) Save(ctx context.Context, board application.Board) error {
	if err := ValidateBoard(board); err != nil {
		return err
	}
	payload, err := json.Marshal(boardRecord{ProjectIDs: board.ProjectIDs, FetchedAt: board.FetchedAt})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	// One atomic replacement; no expiry so upstream failures retain the old board.
	return s.client.Set(ctx, s.key, payload, 0).Err()
}

func ValidateBoard(board application.Board) error {
	if len(board.ProjectIDs) != application.BoardSize || board.FetchedAt.IsZero() {
		return application.ErrInvalidBoard
	}
	seen := make(map[string]bool, application.BoardSize)
	for _, id := range board.ProjectIDs {
		if id == "" || seen[id] {
			return application.ErrInvalidBoard
		}
		seen[id] = true
	}
	return nil
}
