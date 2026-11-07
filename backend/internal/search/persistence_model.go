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

type countCurrentSearchDocumentsParams struct {
	EmbeddingModel  pgtype.Text
	PipelineVersion string
}
