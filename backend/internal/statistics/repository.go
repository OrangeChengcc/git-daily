package statistics

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	db "gitdaily/api/internal/platform/postgres/sqlc"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Totals struct {
	TotalVisits          int64 `json:"totalVisits"`
	TotalRegisteredUsers int64 `json:"totalRegisteredUsers"`
}

type Store interface {
	Get(context.Context) (Totals, error)
	RecordVisit(context.Context, string) (Totals, error)
}

const visitDedupTTL = 24 * time.Hour

type Repository struct {
	queries *db.Queries
	redis   redis.Cmdable
	prefix  string
}

func NewRepository(pool *pgxpool.Pool, client redis.Cmdable) *Repository {
	return &Repository{queries: db.New(pool), redis: client, prefix: "gitdaily:stats:v1:visit:"}
}

var releaseVisit = redis.NewScript(`
if redis.call('GET', KEYS[1]) == ARGV[1] then
    return redis.call('DEL', KEYS[1])
end
return 0
`)

func (r *Repository) Get(ctx context.Context) (Totals, error) {
	row, err := r.queries.GetSiteStatistics(ctx)
	if err != nil {
		return Totals{}, err
	}
	return Totals{TotalVisits: row.TotalVisits, TotalRegisteredUsers: row.TotalRegisteredUsers}, nil
}

func (r *Repository) RecordVisit(ctx context.Context, id string) (Totals, error) {
	var uuid pgtype.UUID
	if err := uuid.Scan(id); err != nil {
		return Totals{}, err
	}
	// Canonicalize UUIDs so different letter casing cannot bypass deduplication.
	key, owner := r.prefix+uuid.String(), rand.Text()
	accepted, err := r.redis.SetNX(ctx, key, owner, visitDedupTTL).Result()
	if err != nil {
		return Totals{}, errors.New("visit deduplication unavailable")
	}
	if !accepted {
		return r.Get(ctx)
	}
	if err := r.queries.RecordSiteVisit(ctx); err != nil {
		var pgError *pgconn.PgError
		if errors.As(err, &pgError) || pgconn.SafeToRetry(err) {
			// Only release when PostgreSQL definitely did not commit. A lost response
			// has an unknown outcome; retaining the claim prevents a double increment.
			cleanupCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = releaseVisit.Run(cleanupCtx, r.redis, []string{key}, owner).Err()
		}
		return Totals{}, err
	}
	// A totals-read failure must not release the claim: the increment succeeded.
	return r.Get(ctx)
}
