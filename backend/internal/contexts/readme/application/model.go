package application

import (
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
)

type ReadmeDetail struct {
	Content     string
	HTML        *string
	SourceURL   string
	CommitSHA   string
	ContentHash string
	FetchedAt   time.Time
}

type SyncCandidate struct {
	Claim        projecttasksapp.Claim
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
	Project      catalogapi.Project
	Readme       *ReadmeDetail
	ReadmeStatus string
	HTMLOnly     bool
}

type DetailOptions struct {
	HTMLOnly bool
}
