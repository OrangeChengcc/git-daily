package postgres

import (
	"github.com/jackc/pgx/v5/pgtype"
)

type userRow struct {
	ID          pgtype.UUID        `gorm:"column:id;type:uuid;primaryKey"`
	GithubID    int64              `gorm:"column:github_id"`
	GithubLogin string             `gorm:"column:github_login"`
	DisplayName pgtype.Text        `gorm:"column:display_name;type:text"`
	AvatarUrl   pgtype.Text        `gorm:"column:avatar_url;type:text"`
	CreatedAt   pgtype.Timestamptz `gorm:"column:created_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
	UpdatedAt   pgtype.Timestamptz `gorm:"column:updated_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
	LastLoginAt pgtype.Timestamptz `gorm:"column:last_login_at;type:timestamptz"`
	// Permanent registration ordinal, allocated transactionally only for a newly created account
	RegistrationNumber int64 `gorm:"column:registration_number"`
}

func (userRow) TableName() string { return "users" }

type createGitHubUserParams struct {
	GithubID           int64
	GithubLogin        string
	DisplayName        pgtype.Text
	AvatarUrl          pgtype.Text
	RegistrationNumber int64
}

type updateGitHubUserParams struct {
	GithubID    int64
	GithubLogin string
	DisplayName pgtype.Text
	AvatarUrl   pgtype.Text
}
