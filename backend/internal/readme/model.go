package readme

import (
	"time"
)

type ReadmeDetail struct {
	Content     string    `json:"content"`
	HTML        *string   `json:"html"`
	SourceURL   string    `json:"sourceUrl"`
	CommitSHA   string    `json:"commitSha,omitempty"`
	ContentHash string    `json:"contentHash"`
	FetchedAt   time.Time `json:"fetchedAt"`
}

type MediaItem struct {
	Position    int32  `json:"position"`
	Kind        string `json:"kind"`
	URL         string `json:"url"`
	AltText     string `json:"altText,omitempty"`
	Title       string `json:"title,omitempty"`
	Recommended bool   `json:"recommended"`
}

type SyncCandidate struct {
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
