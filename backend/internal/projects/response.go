package projects

import (
	"time"
)

type Top100Response struct {
	Projects    []Top100Project `json:"projects"`
	SnapshotID  *int64          `json:"snapshotId"`
	Page        int             `json:"page"`
	PageSize    int             `json:"pageSize"`
	Total       int             `json:"total"`
	Unavailable bool            `json:"unavailable"`
	UpdatedAt   *time.Time      `json:"updatedAt"`
}

type ListResponse struct {
	Projects    []Project `json:"projects"`
	Unavailable bool      `json:"unavailable"`
}

type TrendingResponse struct {
	Projects    []TrendingProject `json:"projects"`
	Period      string            `json:"period"`
	Page        int               `json:"page"`
	PageSize    int               `json:"pageSize"`
	Total       int               `json:"total"`
	Unavailable bool              `json:"unavailable"`
	UpdatedAt   *time.Time        `json:"updatedAt"`
}
