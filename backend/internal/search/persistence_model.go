package search

import (
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/lib/pq"
)

type projectSearchDocumentRow struct {
	ProjectID  string `gorm:"column:project_id;primaryKey"`
	SearchText string `gorm:"column:search_text"`
	// 1024-dimensional Qwen3 embeddings; compare only within the same model and pipeline version
	Embedding       string             `gorm:"column:embedding"`
	ContentHash     string             `gorm:"column:content_hash"`
	EmbeddingModel  pgtype.Text        `gorm:"column:embedding_model;type:text"`
	PipelineVersion string             `gorm:"column:pipeline_version"`
	IndexedAt       pgtype.Timestamptz `gorm:"column:indexed_at;type:timestamptz"`
	CreatedAt       pgtype.Timestamptz `gorm:"column:created_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
	UpdatedAt       pgtype.Timestamptz `gorm:"column:updated_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
}

func (projectSearchDocumentRow) TableName() string { return "project_search_documents" }

type projectSearchIndexJobRow struct {
	ID              int64              `gorm:"column:id;primaryKey"`
	ProjectID       string             `gorm:"column:project_id"`
	ContentHash     string             `gorm:"column:content_hash"`
	EmbeddingModel  string             `gorm:"column:embedding_model"`
	PipelineVersion string             `gorm:"column:pipeline_version"`
	Status          string             `gorm:"column:status"`
	Attempts        int32              `gorm:"column:attempts"`
	AvailableAt     pgtype.Timestamptz `gorm:"column:available_at;type:timestamptz"`
	LockedAt        pgtype.Timestamptz `gorm:"column:locked_at;type:timestamptz"`
	LastError       pgtype.Text        `gorm:"column:last_error;type:text"`
	CreatedAt       pgtype.Timestamptz `gorm:"column:created_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
	FinishedAt      pgtype.Timestamptz `gorm:"column:finished_at;type:timestamptz"`
	SearchText      string             `gorm:"column:search_text"`
}

func (projectSearchIndexJobRow) TableName() string { return "project_search_index_jobs" }

type searchInspirationRow struct {
	ID int64 `gorm:"column:id;primaryKey"`
	// Stable content key for idempotent seed imports; independent of display copy
	Slug string `gorm:"column:slug"`
	// Plain text displayed in the floating inspiration pill
	Label string `gorm:"column:label"`
	// Search input submitted when the pill is clicked
	SearchQuery string `gorm:"column:search_query"`
	// Marquee row, starting at 1; the current page uses rows 1 through 4
	Lane int16 `gorm:"column:lane"`
	// Ascending order within a row; ties are ordered by id
	Position      int32 `gorm:"column:position"`
	IsHighlighted bool  `gorm:"column:is_highlighted"`
	IsEnabled     bool  `gorm:"column:is_enabled"`
	// Inclusive display start; NULL means no start restriction
	StartsAt pgtype.Timestamptz `gorm:"column:starts_at;type:timestamptz"`
	// Exclusive display end; NULL means no expiry
	EndsAt    pgtype.Timestamptz `gorm:"column:ends_at;type:timestamptz"`
	CreatedAt pgtype.Timestamptz `gorm:"column:created_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
	UpdatedAt pgtype.Timestamptz `gorm:"column:updated_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
}

func (searchInspirationRow) TableName() string { return "search_inspirations" }

type createSearchInspirationParams struct {
	Slug          string
	Label         string
	SearchQuery   string
	Lane          int16
	Position      int32
	IsHighlighted bool
	IsEnabled     bool
	StartsAt      pgtype.Timestamptz
	EndsAt        pgtype.Timestamptz
}

type listActiveSearchInspirationsRow struct {
	ID            int64  `gorm:"column:id"`
	Label         string `gorm:"column:label"`
	SearchQuery   string `gorm:"column:search_query"`
	Lane          int16  `gorm:"column:lane"`
	Position      int32  `gorm:"column:position"`
	IsHighlighted bool   `gorm:"column:is_highlighted"`
}

type updateSearchInspirationParams struct {
	ID            int64
	Slug          string
	Label         string
	SearchQuery   string
	Lane          int16
	Position      int32
	IsHighlighted bool
	IsEnabled     bool
	StartsAt      pgtype.Timestamptz
	EndsAt        pgtype.Timestamptz
}

type claimProjectSearchIndexJobsParams struct {
	Model     string
	Pipeline  string
	BatchSize int32
}

type claimProjectSearchIndexJobsRow struct {
	ID              int64  `gorm:"column:id"`
	ProjectID       string `gorm:"column:project_id"`
	SearchText      string `gorm:"column:search_text"`
	ContentHash     string `gorm:"column:content_hash"`
	EmbeddingModel  string `gorm:"column:embedding_model"`
	PipelineVersion string `gorm:"column:pipeline_version"`
	Attempts        int32  `gorm:"column:attempts"`
}

type countCurrentSearchDocumentsParams struct {
	EmbeddingModel  pgtype.Text
	PipelineVersion string
}

type enqueueProjectSearchIndexParams struct {
	ProjectID       string
	SearchText      string
	ContentHash     string
	EmbeddingModel  string
	PipelineVersion string
}

type getProjectSearchDocumentRow struct {
	ProjectID       string             `gorm:"column:project_id"`
	SearchText      string             `gorm:"column:search_text"`
	Embedding       string             `gorm:"column:embedding"`
	ContentHash     string             `gorm:"column:content_hash"`
	EmbeddingModel  pgtype.Text        `gorm:"column:embedding_model;type:text"`
	PipelineVersion string             `gorm:"column:pipeline_version"`
	IndexedAt       pgtype.Timestamptz `gorm:"column:indexed_at;type:timestamptz"`
	CreatedAt       pgtype.Timestamptz `gorm:"column:created_at;type:timestamptz"`
	UpdatedAt       pgtype.Timestamptz `gorm:"column:updated_at;type:timestamptz"`
}

type getSearchSourceRow struct {
	ID                string         `gorm:"column:id"`
	FullName          string         `gorm:"column:full_name"`
	GithubDescription string         `gorm:"column:github_description"`
	Description       string         `gorm:"column:description"`
	Language          pgtype.Text    `gorm:"column:language;type:text"`
	Topics            pq.StringArray `gorm:"column:topics;type:text[]"`
	Readme            string         `gorm:"column:readme"`
}

type listSearchDocumentVersionsRow struct {
	ProjectID       string      `gorm:"column:project_id"`
	ContentHash     string      `gorm:"column:content_hash"`
	EmbeddingModel  pgtype.Text `gorm:"column:embedding_model;type:text"`
	PipelineVersion string      `gorm:"column:pipeline_version"`
}

type listSearchSourcesRow struct {
	ID                string         `gorm:"column:id"`
	FullName          string         `gorm:"column:full_name"`
	GithubDescription string         `gorm:"column:github_description"`
	Description       string         `gorm:"column:description"`
	Language          pgtype.Text    `gorm:"column:language;type:text"`
	Topics            pq.StringArray `gorm:"column:topics;type:text[]"`
	Readme            string         `gorm:"column:readme"`
}

type lockSearchIndexJobParams struct {
	ID       int64
	Attempts int32
}

type markProjectSearchIndexFailedParams struct {
	ID         int64
	Attempts   int32
	RetryDelay pgtype.Interval
	LastError  pgtype.Text
}

type markProjectSearchIndexSucceededParams struct {
	ID       int64
	Attempts int32
}

type searchKeywordCandidatesRow struct {
	ProjectID    string  `gorm:"column:project_id"`
	KeywordScore float64 `gorm:"column:keyword_score"`
}

type searchVectorCandidatesParams struct {
	Embedding string
	Model     pgtype.Text
	Pipeline  string
}

type searchVectorCandidatesRow struct {
	ProjectID  string  `gorm:"column:project_id"`
	Similarity float64 `gorm:"column:similarity"`
}

type upsertProjectSearchDocumentParams struct {
	ProjectID       string
	SearchText      string
	ContentHash     string
	EmbeddingModel  pgtype.Text
	PipelineVersion string
	Embedding       string
}
