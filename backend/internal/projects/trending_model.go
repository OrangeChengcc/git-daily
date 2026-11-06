package projects

import (
	"time"
)

type TrendingProject struct {
	Project
	Growth       int64     `json:"growth"`
	CalculatedAt time.Time `json:"calculatedAt"`
}
