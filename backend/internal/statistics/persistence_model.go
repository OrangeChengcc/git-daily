package statistics

import (
	"github.com/jackc/pgx/v5/pgtype"
)

type siteDailyStatisticRow struct {
	StatisticDate    pgtype.Date `gorm:"column:statistic_date;type:date;primaryKey"`
	NewVisits        int64       `gorm:"column:new_visits"`
	NewRegistrations int64       `gorm:"column:new_registrations"`
}

func (siteDailyStatisticRow) TableName() string { return "site_daily_statistics" }

type getSiteStatisticsRow struct {
	TotalVisits          int64 `gorm:"column:total_visits"`
	TotalRegisteredUsers int64 `gorm:"column:total_registered_users"`
}
