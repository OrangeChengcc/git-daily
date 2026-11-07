package projects

import (
	"time"
)

type TrendingProject struct {
	Project
	Growth       int64
	CalculatedAt time.Time
}
