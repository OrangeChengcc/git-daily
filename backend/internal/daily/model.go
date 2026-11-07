package daily

import "gitdaily/api/internal/projects"

type Owner = projects.Owner

// Result is the published daily recommendation hydrated with current Catalog data.
type DailyResult struct {
	Date        string
	Today       string
	StartDate   string
	Projects    []projects.Project
	Unavailable bool
}

type DailyCandidate struct {
	ProjectID string
	Stars     int64
}
type DailyGenerationResult struct {
	Date    string
	Count   int
	Created bool
}
type Project = projects.Project
type ProjectResponse = projects.ProjectResponse
type ErrorResponse = projects.ErrorResponse

var ErrInvalidDailyDate = projects.ErrInvalidDailyDate

func NewProjectResponse(project Project) ProjectResponse { return projects.NewProjectResponse(project) }
