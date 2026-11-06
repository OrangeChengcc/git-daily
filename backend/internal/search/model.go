package search

import (
	"gitdaily/api/internal/projects"
)

type Hit struct {
	projects.Project
	Score     float64 `json:"score"`
	MatchType string  `json:"matchType"`
}

type KeywordCandidate struct {
	ProjectID    string
	KeywordScore float64
}

type VectorCandidate struct {
	ProjectID  string
	Similarity float64
}

type Source struct {
	ID                string
	FullName          string
	GithubDescription string
	Description       string
	Language          string
	Topics            []string
	Readme            string
}

type DocumentVersion struct {
	ProjectID       string
	ContentHash     string
	EmbeddingModel  string
	PipelineVersion string
}

type IndexJob struct {
	ID              int64
	ProjectID       string
	SearchText      string
	ContentHash     string
	EmbeddingModel  string
	PipelineVersion string
	Attempts        int32
}

type Inspiration struct {
	ID          int64  `json:"id"`
	Label       string `json:"label"`
	Query       string `json:"query"`
	Lane        int16  `json:"lane"`
	Position    int32  `json:"position"`
	Highlighted bool   `json:"highlighted"`
}
