package top100

import (
	"gitdaily/api/internal/projects"
	"time"
)

type Top100Result = projects.Top100Result
type Top100Project = projects.Top100Project
type Board struct {
	ProjectIDs []string
	FetchedAt  time.Time
}
type Project = projects.Project
type ProjectResponse = projects.ProjectResponse
type ErrorResponse = projects.ErrorResponse
type ProjectCache = projects.ProjectCache

type Top100Store = Store
type Top100Client = Client

var ErrNotFound = projects.ErrNotFound

func NewProjectResponse(project Project) ProjectResponse { return projects.NewProjectResponse(project) }
