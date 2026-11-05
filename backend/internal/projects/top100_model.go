package projects

import (
	"time"
)

type Top100Project struct {
	Project
	Rank int `json:"rank"`
}

type Top100Response struct {
	Projects    []Top100Project `json:"projects"`
	SnapshotID  *int64          `json:"snapshotId"`
	Page        int             `json:"page"`
	PageSize    int             `json:"pageSize"`
	Total       int             `json:"total"`
	Unavailable bool            `json:"unavailable"`
	UpdatedAt   *time.Time      `json:"updatedAt"`
}

type Top100Snapshot struct {
	ID           int64
	ProjectCount int
	FetchedAt    time.Time
}
