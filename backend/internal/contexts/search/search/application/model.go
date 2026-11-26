package application

import (
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"

	catalogapi "gitdaily/api/internal/contexts/catalog/api"
)

type Hit struct {
	catalogapi.Project
	Score     float64
	MatchType string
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
	Claim           projecttasksapp.Claim
	ProjectID       string
	SearchText      string
	ContentHash     string
	EmbeddingModel  string
	PipelineVersion string
	Attempts        int32
}

type Inspiration struct {
	ID          int64
	Label       string
	Query       string
	Lane        int16
	Position    int32
	Highlighted bool
}

type SearchResult struct {
	Query           string
	Projects        []Hit
	Mode            string
	Degraded        bool
	IndexedProjects int64
}

type InspirationsResult struct {
	Items []Inspiration
}
