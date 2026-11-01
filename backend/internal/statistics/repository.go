package statistics

import (
	"context"

	db "gitdaily/api/internal/platform/postgres/sqlc"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Totals struct {
	TotalVisits          int64 `json:"totalVisits"`
	TotalRegisteredUsers int64 `json:"totalRegisteredUsers"`
}

type Store interface {
	Get(context.Context) (Totals, error)
	RecordVisit(context.Context, string) (Totals, error)
}

type Repository struct{ queries *db.Queries }

func NewRepository(pool *pgxpool.Pool) *Repository { return &Repository{queries: db.New(pool)} }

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
	if err := r.queries.RecordSiteVisit(ctx, uuid); err != nil {
		return Totals{}, err
	}
	return r.Get(ctx)
}
