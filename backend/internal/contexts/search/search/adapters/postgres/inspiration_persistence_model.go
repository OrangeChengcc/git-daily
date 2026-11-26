package postgres

import (
	"github.com/jackc/pgx/v5/pgtype"
)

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
