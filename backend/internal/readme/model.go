package readme

import (
	"time"

	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/projecttasks"
)

type ReadmeDetail struct {
	Content     string
	HTML        *string
	SourceURL   string
	CommitSHA   string
	ContentHash string
	FetchedAt   time.Time
}

type MediaItem struct {
	Position    int32
	Kind        string
	URL         string
	AltText     string
	Title       string
	Recommended bool
}

type SyncCandidate struct {
	Claim        projecttasks.Claim
	ID           string
	Repository   string
	FailureCount int32
}

type RenderCandidate struct {
	ProjectID   string
	SourceURL   string
	ContentHash string
	Content     string
}

type DetailResult struct {
	Project      projects.Project
	Readme       *ReadmeDetail
	ReadmeStatus string
	HTMLOnly     bool
}

type DetailOptions struct {
	HTMLOnly bool
}

type MediaResult struct {
	Media []MediaItem
}
