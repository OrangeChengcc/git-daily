package application

import (
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
)

type TrendingResult struct {
	Projects    []TrendingProject
	Period      string
	Page        int
	PageSize    int
	Total       int
	Unavailable bool
	UpdatedAt   *time.Time
}

type TrendingProject struct {
	catalogapi.Project
	Growth       int64
	CalculatedAt time.Time
}
type Project = catalogapi.Project
type Owner = catalogapi.Owner

var ErrNotFound = catalogapi.ErrNotFound

type OfficialTrendingStore = OfficialStore
type TrendingCache = Cache
type OfficialTrendingClient = OfficialClient
