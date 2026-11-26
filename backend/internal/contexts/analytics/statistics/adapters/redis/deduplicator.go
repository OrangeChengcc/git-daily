package redis

import (
	"context"
	"crypto/rand"
	"errors"
	application "gitdaily/api/internal/contexts/analytics/statistics/application"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/redis/go-redis/v9"
)

const visitDedupTTL = 24 * time.Hour

type RedisDeduplicator struct {
	client redis.Cmdable
	prefix string
}

func NewRedisDeduplicator(client redis.Cmdable) *RedisDeduplicator {
	return &RedisDeduplicator{client: client, prefix: "gitdaily:stats:v1:visit:"}
}

func (d *RedisDeduplicator) Acquire(ctx context.Context, id string) (application.VisitClaim, bool, error) {
	var uuid pgtype.UUID
	if err := uuid.Scan(id); err != nil {
		return application.VisitClaim{}, false, err
	}
	if d.client == nil {
		return application.VisitClaim{}, false, errors.New("visit deduplication unavailable")
	}
	owner := rand.Text()
	result, err := acquireVisit.Run(ctx, d.client, []string{d.prefix + "index", d.prefix + uuid.String()}, owner, int64(visitDedupTTL/time.Second)).Int64()
	if err != nil || result < 0 {
		return application.VisitClaim{}, false, errors.New("visit deduplication unavailable or capacity reached")
	}
	return application.VisitClaim{Key: d.prefix + uuid.String(), Owner: owner}, result == 1, nil
}

var releaseVisit = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
    redis.call('ZREM',KEYS[2],KEYS[1])
    return redis.call('DEL', KEYS[1])
end
return 0
`)

func (d *RedisDeduplicator) Release(ctx context.Context, claim application.VisitClaim) error {
	if d.client == nil || claim.Key == "" || claim.Owner == "" {
		return nil
	}
	return releaseVisit.Run(ctx, d.client, []string{claim.Key, d.prefix + "index"}, claim.Owner).Err()
}

var acquireVisit = redis.NewScript(`
local now=tonumber(redis.call('TIME')[1])
if redis.call('EXISTS',KEYS[2])==1 then return 0 end
redis.call('ZREMRANGEBYSCORE',KEYS[1],'-inf',now)
if redis.call('ZCARD',KEYS[1])>=50000 then return -1 end
redis.call('SET',KEYS[2],ARGV[1],'EX',ARGV[2])
redis.call('ZADD',KEYS[1],now+tonumber(ARGV[2]),KEYS[2])
redis.call('EXPIRE',KEYS[1],tonumber(ARGV[2])+1)
return 1
`)
