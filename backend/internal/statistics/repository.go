package statistics

import (
	"context"
	"crypto/rand"
	"encoding/json"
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

const (
	visitDedupTTL          = 24 * time.Hour
	statisticsCacheTTL     = 3 * time.Second
	statisticsCacheTimeout = 150 * time.Millisecond
)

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
	// The footer is informational, so a short-lived cache avoids a database
	// aggregate for repeated reads. Redis failures fall back to the
	// database because reading existing totals must remain available during a
	// deduplication outage.
	if cached, ok := r.getCachedTotals(ctx); ok {
		return cached, nil
	}
	return r.getFresh(ctx)
}

func (r *Repository) getFresh(ctx context.Context) (Totals, error) {
	row, err := r.queries.GetSiteStatistics(ctx)
	if err != nil {
		return Totals{}, err
	}
	totals := Totals{TotalVisits: row.TotalVisits, TotalRegisteredUsers: row.TotalRegisteredUsers}
	r.cacheTotals(ctx, totals)
	return totals, nil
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
	return r.getFresh(ctx)
}

func (r *Repository) cacheKey() string { return r.prefix + "totals" }

func (r *Repository) getCachedTotals(ctx context.Context) (Totals, bool) {
	if r.redis == nil {
		return Totals{}, false
	}
	cacheCtx, cancel := context.WithTimeout(ctx, statisticsCacheTimeout)
	defer cancel()
	value, err := r.redis.Get(cacheCtx, r.cacheKey()).Result()
	if err != nil {
		return Totals{}, false
	}
	var cached struct {
		TotalVisits          *int64 `json:"totalVisits"`
		TotalRegisteredUsers *int64 `json:"totalRegisteredUsers"`
	}
	if err := json.Unmarshal([]byte(value), &cached); err != nil || cached.TotalVisits == nil || cached.TotalRegisteredUsers == nil || *cached.TotalVisits < 0 || *cached.TotalRegisteredUsers < 0 {
		return Totals{}, false
	}
	return Totals{TotalVisits: *cached.TotalVisits, TotalRegisteredUsers: *cached.TotalRegisteredUsers}, true
}

func (r *Repository) cacheTotals(ctx context.Context, totals Totals) {
	if r.redis == nil {
		return
	}
	value, err := json.Marshal(totals)
	if err != nil {
		return
	}
	// Cache writes are best effort. The PostgreSQL aggregate remains the source
	// of truth when Redis is unavailable or contains malformed data.
	cacheCtx, cancel := context.WithTimeout(ctx, statisticsCacheTimeout)
	defer cancel()
	_ = r.redis.Set(cacheCtx, r.cacheKey(), value, statisticsCacheTTL).Err()
}
