package postgres

import (
	"github.com/jackc/pgx/v5/pgtype"

	platformpostgres "gitdaily/api/internal/platform/postgres"
)

type getProjectSearchDocumentRow struct {
	ProjectID       string      `gorm:"column:project_id"`
	ContentHash     string      `gorm:"column:content_hash"`
	EmbeddingModel  pgtype.Text `gorm:"column:embedding_model;type:text"`
	PipelineVersion string      `gorm:"column:pipeline_version"`
	HasEmbedding    bool        `gorm:"column:has_embedding"`
}

type getSearchSourceRow struct {
	ID                string                       `gorm:"column:id"`
	FullName          string                       `gorm:"column:full_name"`
	GithubDescription string                       `gorm:"column:github_description"`
	Language          pgtype.Text                  `gorm:"column:language;type:text"`
	Topics            platformpostgres.StringArray `gorm:"column:topics;type:text[]"`
	Readme            string                       `gorm:"column:readme"`
}

type listSearchDocumentVersionsRow struct {
	ProjectID       string      `gorm:"column:project_id"`
	ContentHash     string      `gorm:"column:content_hash"`
	EmbeddingModel  pgtype.Text `gorm:"column:embedding_model;type:text"`
	PipelineVersion string      `gorm:"column:pipeline_version"`
}

type listSearchSourcesRow struct {
	ID                string                       `gorm:"column:id"`
	FullName          string                       `gorm:"column:full_name"`
	GithubDescription string                       `gorm:"column:github_description"`
	Language          pgtype.Text                  `gorm:"column:language;type:text"`
	Topics            platformpostgres.StringArray `gorm:"column:topics;type:text[]"`
	Readme            string                       `gorm:"column:readme"`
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
