package top100

import (
	"context"
	"encoding/json"
	"errors"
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

func (s *RedisStore) Load(ctx context.Context) (Board, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	payload, err := s.client.Get(ctx, s.key).Bytes()
	if errors.Is(err, redis.Nil) {
		return Board{}, ErrNotFound
	}
	if err != nil {
		return Board{}, err
	}
	var record boardRecord
	if err := json.Unmarshal(payload, &record); err != nil {
		return Board{}, ErrInvalidBoard
	}
	board := Board{ProjectIDs: record.ProjectIDs, FetchedAt: record.FetchedAt}
	if err := validateBoard(board); err != nil {
		return Board{}, err
	}
	return board, nil
}

func (s *RedisStore) Save(ctx context.Context, board Board) error {
	if err := validateBoard(board); err != nil {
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

func validateBoard(board Board) error {
	if len(board.ProjectIDs) != top100Limit || board.FetchedAt.IsZero() {
		return ErrInvalidBoard
	}
	seen := make(map[string]bool, top100Limit)
	for _, id := range board.ProjectIDs {
		if id == "" || seen[id] {
			return ErrInvalidBoard
		}
		seen[id] = true
	}
	return nil
}
