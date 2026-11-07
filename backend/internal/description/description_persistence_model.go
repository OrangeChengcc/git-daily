package description

import (
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/lib/pq"
)

type descriptionJobRow struct {
	ProjectID         string         `gorm:"column:project_id"`
	Name              string         `gorm:"column:name"`
	GitHubDescription string         `gorm:"column:github_description"`
	Topics            pq.StringArray `gorm:"column:topics;type:text[]"`
	Attempts          int32          `gorm:"column:attempts"`
}

type projectEnrichmentRow struct {
	ProjectID   string             `gorm:"column:project_id;primaryKey"`
	Description string             `gorm:"column:description"`
	Status      string             `gorm:"column:status"`
	Attempts    int32              `gorm:"column:attempts"`
	AvailableAt pgtype.Timestamptz `gorm:"column:available_at;type:timestamptz"`
	LockedAt    pgtype.Timestamptz `gorm:"column:locked_at;type:timestamptz"`
	LastError   pgtype.Text        `gorm:"column:last_error;type:text"`
	CreatedAt   pgtype.Timestamptz `gorm:"column:created_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
	UpdatedAt   pgtype.Timestamptz `gorm:"column:updated_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
}

func (projectEnrichmentRow) TableName() string { return "project_enrichments" }
