package trending

import "gitdaily/api/internal/projects"

type TrendingResult = projects.TrendingResult
type TrendingProject = projects.TrendingProject
type Project = projects.Project
type ProjectResponse = projects.ProjectResponse
type ErrorResponse = projects.ErrorResponse
type ProjectCache = projects.ProjectCache

type OfficialTrendingStore = OfficialStore
type TrendingCache = Cache

type GitHubClient = projects.GitHubClient
type OfficialTrendingClient = OfficialClient

var ErrNotFound = projects.ErrNotFound

func NewProjectResponse(project Project) ProjectResponse { return projects.NewProjectResponse(project) }
