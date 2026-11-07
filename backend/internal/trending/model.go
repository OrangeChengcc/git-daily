package trending

import (
	"time"

	"gitdaily/api/internal/projects"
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
	projects.Project
	Growth       int64
	CalculatedAt time.Time
}
type Project = projects.Project
type Owner = projects.Owner
type ProjectResponse = projects.ProjectResponse
type ErrorResponse = projects.ErrorResponse
type ProjectCache = projects.ProjectCache

type OfficialTrendingStore = OfficialStore
type TrendingCache = Cache

type GitHubClient = projects.GitHubClient
type OfficialTrendingClient = OfficialClient

var ErrNotFound = projects.ErrNotFound

func NewProjectResponse(project Project) ProjectResponse { return projects.NewProjectResponse(project) }
