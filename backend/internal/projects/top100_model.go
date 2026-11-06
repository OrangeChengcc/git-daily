package projects

import (
	"time"
)

type Top100Project struct {
	Project
	Rank int `json:"rank"`
}

type Top100Snapshot struct {
	ID           int64
	ProjectCount int
	FetchedAt    time.Time
}
