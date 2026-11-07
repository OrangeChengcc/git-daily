package daily

import "gitdaily/api/internal/projects"

type DailyResult = projects.DailyResult
type DailyCandidate = projects.DailyCandidate
type DailyGenerationResult = projects.DailyGenerationResult
type Project = projects.Project
type ProjectResponse = projects.ProjectResponse
type ErrorResponse = projects.ErrorResponse

type DailyStore = Store
type DailyCache = Cache

var ErrInvalidDailyDate = projects.ErrInvalidDailyDate

func NewProjectResponse(project Project) ProjectResponse { return projects.NewProjectResponse(project) }
