package application

import (
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
)

type Top100Result struct {
	Projects    []Top100Project
	Page        int
	PageSize    int
	Total       int
	Unavailable bool
	UpdatedAt   *time.Time
}

type Top100Project struct {
	catalogapi.Project
	Rank int
}
type Board struct {
	ProjectIDs []string
	FetchedAt  time.Time
}
type Project = catalogapi.Project

var ErrNotFound = catalogapi.ErrNotFound
