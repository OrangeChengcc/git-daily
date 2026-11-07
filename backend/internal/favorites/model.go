package favorites

import "gitdaily/api/internal/projects"

type ListResult struct {
	ProjectIDs []string
}

type ProjectListResult struct {
	Projects []projects.Project
}
