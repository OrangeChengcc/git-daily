package application

import (
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"

	catalogapi "gitdaily/api/internal/contexts/catalog/api"
)

type SyncCandidate struct {
	Claim        projecttasksapp.Claim
	ID           string
	GitHubID     int64
	Repository   string
	FailureCount int32
}

type ListResult struct {
	Projects    []Project
	Unavailable bool
}

type Owner = catalogapi.Owner
type Project = catalogapi.Project
type ProjectRecord = catalogapi.ProjectRecord

var ErrNotFound = catalogapi.ErrNotFound
