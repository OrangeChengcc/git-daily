package description

import (
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/lib/pq"
)

type descriptionJobRow struct {
	ProjectID         string             `gorm:"column:project_id"`
	Name              string             `gorm:"column:name"`
	GitHubDescription string             `gorm:"column:github_description"`
	Topics            pq.StringArray     `gorm:"column:topics;type:text[]"`
	Description       string             `gorm:"column:description"`
	SyncedAt          pgtype.Timestamptz `gorm:"column:synced_at;type:timestamptz"`
	InputHash         string             `gorm:"column:input_hash"`
}
