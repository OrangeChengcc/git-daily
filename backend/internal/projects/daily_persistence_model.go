package projects

import "time"

type dailyRecommendationRow struct {
	RecommendationDate time.Time `gorm:"column:recommendation_date;type:date;primaryKey"`
	Position           int16     `gorm:"column:position;primaryKey"`
	ProjectID          string    `gorm:"column:project_id"`
}

func (dailyRecommendationRow) TableName() string { return "daily_recommendations" }

type dailyCandidateRow struct {
	ProjectID string `gorm:"column:project_id"`
	Stars     int64  `gorm:"column:stars"`
}
