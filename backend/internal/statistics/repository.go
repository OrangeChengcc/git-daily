package statistics

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type Repository struct {
	queries *queries
}

func NewRepository(database *gorm.DB) *Repository {
	return &Repository{queries: newQueries(database)}
}

func (r *Repository) Get(ctx context.Context) (Totals, error) {
	row, err := r.queries.GetSiteStatistics(ctx)
	if err != nil {
		return Totals{}, err
	}
	return Totals{TotalVisits: row.TotalVisits, TotalRegisteredUsers: row.TotalRegisteredUsers}, nil
}

func (r *Repository) IncrementVisit(ctx context.Context) error {
	err := r.queries.RecordSiteVisit(ctx)
	if err == nil {
		return nil
	}
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) || pgconn.SafeToRetry(err) {
		return &RetryableWriteError{Err: err}
	}
	return err
}
