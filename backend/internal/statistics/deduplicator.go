package statistics

import (
	"context"
	"crypto/rand"
	"errors"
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

func (d *RedisDeduplicator) Acquire(ctx context.Context, id string) (VisitClaim, bool, error) {
	var uuid pgtype.UUID
	if err := uuid.Scan(id); err != nil {
		return VisitClaim{}, false, err
	}
	if d.client == nil {
		return VisitClaim{}, false, errors.New("visit deduplication unavailable")
	}
	owner := rand.Text()
	accepted, err := d.client.SetNX(ctx, d.prefix+uuid.String(), owner, visitDedupTTL).Result()
	if err != nil {
		return VisitClaim{}, false, errors.New("visit deduplication unavailable")
	}
	return VisitClaim{key: d.prefix + uuid.String(), owner: owner}, accepted, nil
}

var releaseVisit = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
    return redis.call('DEL', KEYS[1])
end
return 0
`)

func (d *RedisDeduplicator) Release(ctx context.Context, claim VisitClaim) error {
	if d.client == nil || claim.key == "" || claim.owner == "" {
		return nil
	}
	return releaseVisit.Run(ctx, d.client, []string{claim.key}, claim.owner).Err()
}
