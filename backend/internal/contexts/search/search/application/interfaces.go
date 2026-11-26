package application

import (
	"context"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/api"
)

type Store interface {
	Release(context.Context, []projecttasksapp.Claim) error
	Keywords(context.Context, string) ([]KeywordCandidate, error)
	CountDocuments(context.Context, string, string) (int64, error)
	Vectors(context.Context, []float32, string, string) ([]VectorCandidate, error)
	Inspirations(context.Context) ([]Inspiration, error)
	Sources(context.Context) ([]Source, error)
	Versions(context.Context) ([]DocumentVersion, error)
	Enqueue(context.Context, IndexJob) error
	Claim(context.Context, string, string, int32) ([]IndexJob, error)
	Fail(context.Context, IndexJob, time.Duration, string) error
	Publish(context.Context, IndexJob, []float32) error
}

type QueryCache interface {
	Get(context.Context, string) ([]float32, bool)
	Set(context.Context, string, []float32)
}

type Embedder interface {
	Embed(context.Context, []string) ([][]float32, error)
	Model() string
}

// ProjectReader supplies business projects without exposing another module's rows.
type ProjectReader interface {
	ProjectsByIDs(context.Context, []string) ([]catalogapi.Project, error)
}

// EmbeddingBudget bounds paid anonymous query calls across all API instances.
type EmbeddingBudget interface {
	AllowEmbedding(context.Context) (bool, error)
}
