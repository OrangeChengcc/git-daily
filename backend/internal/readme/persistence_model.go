package readme

import (
	"github.com/jackc/pgx/v5/pgtype"
)

type projectReadmeRow struct {
	ProjectID    string             `gorm:"column:project_id;primaryKey"`
	SourceUrl    string             `gorm:"column:source_url"`
	CommitSha    pgtype.Text        `gorm:"column:commit_sha;type:text"`
	ContentHash  string             `gorm:"column:content_hash"`
	Content      string             `gorm:"column:content"`
	ContentBytes int32              `gorm:"column:content_bytes"`
	Etag         pgtype.Text        `gorm:"column:etag;type:text"`
	FetchedAt    pgtype.Timestamptz `gorm:"column:fetched_at;type:timestamptz"`
	UpdatedAt    pgtype.Timestamptz `gorm:"column:updated_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
}

func (projectReadmeRow) TableName() string { return "project_readmes" }

type projectReadmeMediumRow struct {
	ProjectID   string      `gorm:"column:project_id;primaryKey"`
	ReadmeHash  string      `gorm:"column:readme_hash"`
	Position    int32       `gorm:"column:position;primaryKey"`
	Kind        string      `gorm:"column:kind"`
	Url         string      `gorm:"column:url"`
	AltText     pgtype.Text `gorm:"column:alt_text;type:text"`
	Title       pgtype.Text `gorm:"column:title;type:text"`
	Recommended bool        `gorm:"column:recommended"`
}

func (projectReadmeMediumRow) TableName() string { return "project_readme_media" }

type projectReadmeRenderRow struct {
	ProjectID       string             `gorm:"column:project_id;primaryKey"`
	ReadmeHash      string             `gorm:"column:readme_hash"`
	SourceUrl       string             `gorm:"column:source_url"`
	RendererVersion string             `gorm:"column:renderer_version"`
	Html            string             `gorm:"column:html"`
	RenderedAt      pgtype.Timestamptz `gorm:"column:rendered_at;type:timestamptz"`
}

func (projectReadmeRenderRow) TableName() string { return "project_readme_renders" }

type projectReadmeSyncStateRow struct {
	ProjectID string `gorm:"column:project_id;primaryKey"`
	// Next scheduled README check; defaults to immediately due for a new state
	NextCheckAt pgtype.Timestamptz `gorm:"column:next_check_at;type:timestamptz"`
	// Last successful README check, including checks with unchanged content; NULL before the first success
	LastCheckedAt pgtype.Timestamptz `gorm:"column:last_checked_at;type:timestamptz"`
	// Consecutive failed README checks; reset to zero after success
	FailureCount int32  `gorm:"column:failure_count"`
	Status       string `gorm:"column:status"`
}

func (projectReadmeSyncStateRow) TableName() string { return "project_readme_sync_state" }

type completeReadmeCheckParams struct {
	Status      string
	CheckedAt   pgtype.Timestamptz
	NextCheckAt pgtype.Timestamptz
	ProjectID   string
}

type failReadmeCheckParams struct {
	NextCheckAt pgtype.Timestamptz
	ProjectID   string
}

type getProjectReadmeDetailParams struct {
	RendererVersion string
	ProjectID       string
}

type getProjectReadmeDetailRow struct {
	SourceUrl   string             `gorm:"column:source_url"`
	CommitSha   pgtype.Text        `gorm:"column:commit_sha;type:text"`
	ContentHash string             `gorm:"column:content_hash"`
	Content     string             `gorm:"column:content"`
	FetchedAt   pgtype.Timestamptz `gorm:"column:fetched_at;type:timestamptz"`
	Html        pgtype.Text        `gorm:"column:html;type:text"`
	RenderedAt  pgtype.Timestamptz `gorm:"column:rendered_at;type:timestamptz"`
}

type insertProjectReadmeMediaParams struct {
	ProjectID   string
	ReadmeHash  string
	Position    int32
	Kind        string
	Url         string
	AltText     pgtype.Text
	Title       pgtype.Text
	Recommended bool
}

type listCurrentProjectReadmeMediaRow struct {
	Position    int32       `gorm:"column:position"`
	Kind        string      `gorm:"column:kind"`
	Url         string      `gorm:"column:url"`
	AltText     pgtype.Text `gorm:"column:alt_text;type:text"`
	Title       pgtype.Text `gorm:"column:title;type:text"`
	Recommended bool        `gorm:"column:recommended"`
}

type listReadmeCandidatesParams struct {
	DueAt       pgtype.Timestamptz
	InitialOnly bool
	BatchSize   int32
}

type listReadmeCandidatesRow struct {
	ID           string `gorm:"column:id"`
	Repository   string `gorm:"column:repository"`
	FailureCount int32  `gorm:"column:failure_count"`
}

type listReadmeRenderCandidatesRow struct {
	ProjectID   string `gorm:"column:project_id"`
	SourceUrl   string `gorm:"column:source_url"`
	ContentHash string `gorm:"column:content_hash"`
	Content     string `gorm:"column:content"`
}

type lockProjectReadmeRow struct {
	ContentHash string `gorm:"column:content_hash"`
	SourceUrl   string `gorm:"column:source_url"`
}

type upsertProjectReadmeParams struct {
	ProjectID    string
	SourceUrl    string
	CommitSha    pgtype.Text
	ContentHash  string
	Content      string
	ContentBytes int32
	Etag         pgtype.Text
	FetchedAt    pgtype.Timestamptz
}

type upsertProjectReadmeRenderParams struct {
	ProjectID       string
	ReadmeHash      string
	SourceUrl       string
	RendererVersion string
	Html            string
}
