package redis

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisStore struct {
	client redis.Cmdable
	prefix string
}

func NewRedisStore(client redis.Cmdable) *RedisStore {
	return &RedisStore{client: client, prefix: "gitdaily:auth:v1:"}
}

// WithPrefix sets the Redis key namespace before the store is used.
func (s *RedisStore) WithPrefix(prefix string) *RedisStore {
	s.prefix = prefix
	return s
}

func Digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func (s *RedisStore) SaveFlow(ctx context.Context, state, browser string, flow application.Flow) error {
	return s.save(ctx, s.prefix+"flow:"+Digest(state+":"+browser), flowRecord(flow), application.FlowTTL)
}

func (s *RedisStore) ConsumeFlow(ctx context.Context, state, browser string) (application.Flow, error) {
	// The browser secret is part of the key: a callback from another browser cannot consume this flow.
	data, err := s.client.GetDel(ctx, s.prefix+"flow:"+Digest(state+":"+browser)).Bytes()
	var flow flowRecord
	err = decodeRecord(data, err, &flow)
	return application.Flow(flow), err
}

func (s *RedisStore) SaveSession(ctx context.Context, token string, session application.Session, ttl time.Duration) error {
	return s.save(ctx, s.prefix+"session:"+Digest(token), sessionRecord(session), ttl)
}

// SET runs first: Redis scripts are atomic but do not roll back command errors.
// If SET fails (for example, Redis rejects writes), DEL is never executed.
var replaceSessionScript = redis.NewScript(`
redis.call('SET', KEYS[1], ARGV[1], 'PX', ARGV[2])
if #KEYS == 2 then redis.call('DEL', KEYS[2]) end
return 1
`)

func (s *RedisStore) ReplaceSession(ctx context.Context, previous, token string, session application.Session, ttl time.Duration) error {
	if !application.ValidToken(token) || token == previous || ttl.Milliseconds() <= 0 {
		return fmt.Errorf("invalid session replacement")
	}
	data, err := json.Marshal(sessionRecord(session))
	if err != nil {
		return err
	}
	keys := []string{s.prefix + "session:" + Digest(token)}
	if application.ValidToken(previous) {
		keys = append(keys, s.prefix+"session:"+Digest(previous))
	}
	return replaceSessionScript.Run(ctx, s.client, keys, data, ttl.Milliseconds()).Err()
}

func (s *RedisStore) GetSession(ctx context.Context, token string) (application.Session, error) {
	data, err := s.client.Get(ctx, s.prefix+"session:"+Digest(token)).Bytes()
	var session sessionRecord
	err = decodeRecord(data, err, &session)
	return application.Session(session), err
}

func (s *RedisStore) DeleteSession(ctx context.Context, token string) error {
	return s.client.Del(ctx, s.prefix+"session:"+Digest(token)).Err()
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
		return application.ErrNotFound
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

type flowRecord struct {
	Verifier string `json:"verifier"`
	ReturnTo string `json:"returnTo"`
}

type sessionRecord struct {
	UserID    string    `json:"userId"`
	CreatedAt time.Time `json:"createdAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}
