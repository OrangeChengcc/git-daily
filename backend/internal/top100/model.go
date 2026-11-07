package top100

import (
	"time"

	"gitdaily/api/internal/projects"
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
	projects.Project
	Rank int
}
type Board struct {
	ProjectIDs []string
	FetchedAt  time.Time
}
type Project = projects.Project
type ProjectResponse = projects.ProjectResponse
type ErrorResponse = projects.ErrorResponse
type ProjectCache = projects.ProjectCache

var ErrNotFound = projects.ErrNotFound

func NewProjectResponse(project Project) ProjectResponse { return projects.NewProjectResponse(project) }
