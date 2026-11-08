package favorites

import (
	"time"

	"gitdaily/api/internal/projects"
)

type ListResult struct {
	ProjectIDs []string
}

type ProjectListResult struct {
	Projects []projects.Project
}

// ResolvedProject links a GitHub Star payload to the stable local project ID.
type ResolvedProject struct {
	GitHubID       int64
	RepositoryPath string
	ProjectID      string
}

// SyncedFavorite is the compact relation update written during a full sync.
type SyncedFavorite struct {
	ProjectID string
	StarredAt time.Time
}
