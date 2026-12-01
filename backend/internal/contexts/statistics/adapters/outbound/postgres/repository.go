package postgres

import (
	"context"
	"database/sql"
	"errors"
	"gitdaily/api/internal/contexts/statistics/application/getstatistics"
	"gitdaily/api/internal/contexts/statistics/application/recordvisit"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm"
)

type Repository struct {
	database *gorm.DB
}

func NewRepository(database *gorm.DB) *Repository {
	return &Repository{database: database}
}

func (r *Repository) Get(ctx context.Context) (getstatistics.Totals, error) {
	var row getSiteStatisticsRow
	result := r.database.WithContext(ctx).Raw(getSiteStatistics).Scan(&row)
	if result.Error != nil {
		return getstatistics.Totals{}, result.Error
	}
	if result.RowsAffected == 0 {
		return getstatistics.Totals{}, sql.ErrNoRows
	}
	return getstatistics.Totals{TotalVisits: row.TotalVisits, TotalRegisteredUsers: row.TotalRegisteredUsers}, nil
}

func (r *Repository) IncrementVisit(ctx context.Context) error {
	err := r.database.WithContext(ctx).Exec(recordSiteVisit).Error
	if err == nil {
		return nil
	}
	var pgError *pgconn.PgError
	if errors.As(err, &pgError) || pgconn.SafeToRetry(err) {
		return &recordvisit.RetryableWriteError{Err: err}
	}
	return err
}

const getSiteStatistics = `SELECT COALESCE(sum(new_visits), 0)::bigint AS total_visits,
       COALESCE(sum(new_registrations), 0)::bigint AS total_registered_users
FROM site_daily_statistics
`

const recordSiteVisit = `INSERT INTO site_daily_statistics (statistic_date, new_visits)
VALUES ((now() AT TIME ZONE 'Asia/Shanghai')::date, 1)
ON CONFLICT (statistic_date) DO UPDATE
SET new_visits = site_daily_statistics.new_visits + 1
`
