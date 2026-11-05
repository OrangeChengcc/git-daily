package projects

import (
	"time"
)

type TrendingProject struct {
	Project
	Growth       int64     `json:"growth"`
	CalculatedAt time.Time `json:"calculatedAt"`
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
