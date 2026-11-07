package description

import (
	"github.com/lib/pq"
)

type descriptionJobRow struct {
	ProjectID         string         `gorm:"column:project_id"`
	Name              string         `gorm:"column:name"`
	GitHubDescription string         `gorm:"column:github_description"`
	Topics            pq.StringArray `gorm:"column:topics;type:text[]"`
	Attempts          int32          `gorm:"column:attempts"`
}
