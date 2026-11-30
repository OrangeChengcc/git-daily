package postgres

type getSiteStatisticsRow struct {
	TotalVisits          int64 `gorm:"column:total_visits"`
	TotalRegisteredUsers int64 `gorm:"column:total_registered_users"`
}
