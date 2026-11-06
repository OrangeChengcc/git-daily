package statistics

import (
	"context"
	"database/sql"

	"gorm.io/gorm"
)

type queries struct{ db *gorm.DB }

func newQueries(database *gorm.DB) *queries    { return &queries{db: database} }
func (q *queries) WithTx(tx *gorm.DB) *queries { return newQueries(tx) }

const getSiteStatistics = `SELECT COALESCE(sum(new_visits), 0)::bigint AS total_visits,
       COALESCE(sum(new_registrations), 0)::bigint AS total_registered_users
FROM site_daily_statistics
`

func (q *queries) GetSiteStatistics(ctx context.Context) (getSiteStatisticsRow, error) {
	var row getSiteStatisticsRow
	result := q.db.WithContext(ctx).Raw(getSiteStatistics).Scan(&row)
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}

const recordSiteVisit = `INSERT INTO site_daily_statistics (statistic_date, new_visits)
VALUES ((now() AT TIME ZONE 'Asia/Shanghai')::date, 1)
ON CONFLICT (statistic_date) DO UPDATE
SET new_visits = site_daily_statistics.new_visits + 1
`

func (q *queries) RecordSiteVisit(ctx context.Context) error {
	return q.db.WithContext(ctx).Exec(recordSiteVisit).Error
}
