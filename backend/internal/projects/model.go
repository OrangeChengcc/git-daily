package projects

import (
	"time"
)

type Owner struct {
	Login     string
	AvatarURL string
}

type Project struct {
	Owner             *Owner
	License           *string
	GitHubID          *int64
	GitHubName        *string
	FullName          *string
	HTMLURL           *string
	SubscribersCount  *int64
	Disabled          bool
	Visibility        *string
	Fork              bool
	IsTemplate        bool
	CloneURL          *string
	SSHURL            *string
	ID                string
	Description       string
	Language          string
	Stars             *int64
	Forks             *int64
	GitHubDescription *string
	CreatedAt         *time.Time
	UpdatedAt         *time.Time
	PushedAt          *time.Time
	OpenIssues        *int64
	DefaultBranch     string
	Topics            []string
	Homepage          *string
	Archived          bool
	DataAvailable     bool
	SyncedAt          *time.Time
}

// ProjectRecord carries availability metadata alongside the public project model.
type ProjectRecord struct {
	Project    Project
	SyncFailed bool
}

type SyncCandidate struct {
	ID           string
	GitHubID     int64
	Repository   string
	FailureCount int32
}

type ListResult struct {
	Projects    []Project
	Unavailable bool
}

type Top100Result struct {
	Projects    []Top100Project
	Page        int
	PageSize    int
	Total       int
	Unavailable bool
	UpdatedAt   *time.Time
}

type TrendingResult struct {
	Projects    []TrendingProject
	Period      string
	Page        int
	PageSize    int
	Total       int
	Unavailable bool
	UpdatedAt   *time.Time
}
