package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

const flowTTL = 10 * time.Minute

type RedisStore struct {
	client redis.Cmdable
	prefix string
}

func NewRedisStore(client redis.Cmdable) *RedisStore {
	return &RedisStore{client: client, prefix: "gitdaily:auth:v1:"}
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (s *RedisStore) SaveFlow(ctx context.Context, state, browser string, flow Flow) error {
	return s.save(ctx, s.prefix+"flow:"+digest(state+":"+browser), flow, flowTTL)
}

func (s *RedisStore) ConsumeFlow(ctx context.Context, state, browser string) (Flow, error) {
	// The browser secret is part of the key: a callback from another browser cannot consume this flow.
	data, err := s.client.GetDel(ctx, s.prefix+"flow:"+digest(state+":"+browser)).Bytes()
	var flow Flow
	err = decodeRecord(data, err, &flow)
	return flow, err
}

func (s *RedisStore) SaveSession(ctx context.Context, token string, session Session, ttl time.Duration) error {
	return s.save(ctx, s.prefix+"session:"+digest(token), session, ttl)
}

func (s *RedisStore) GetSession(ctx context.Context, token string) (Session, error) {
	data, err := s.client.Get(ctx, s.prefix+"session:"+digest(token)).Bytes()
	var session Session
	err = decodeRecord(data, err, &session)
	return session, err
}

func (s *RedisStore) DeleteSession(ctx context.Context, token string) error {
	return s.client.Del(ctx, s.prefix+"session:"+digest(token)).Err()
}

func (s *RedisStore) save(ctx context.Context, key string, value any, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, key, data, ttl).Err()
}

func decodeRecord(data []byte, err error, target any) error {
	if errors.Is(err, redis.Nil) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}
