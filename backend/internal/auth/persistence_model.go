package auth

import (
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/lib/pq"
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

type userGithubTokenRow struct {
	UserID                pgtype.UUID        `gorm:"column:user_id;type:uuid;primaryKey"`
	AccessToken           []byte             `gorm:"column:access_token"`
	RefreshToken          []byte             `gorm:"column:refresh_token"`
	AccessTokenExpiresAt  pgtype.Timestamptz `gorm:"column:access_token_expires_at;type:timestamptz"`
	RefreshTokenExpiresAt pgtype.Timestamptz `gorm:"column:refresh_token_expires_at;type:timestamptz"`
	Scopes                pq.StringArray     `gorm:"column:scopes;type:text[]"`
	UpdatedAt             pgtype.Timestamptz `gorm:"column:updated_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
	RevokedAt             pgtype.Timestamptz `gorm:"column:revoked_at;type:timestamptz"`
}

func (userGithubTokenRow) TableName() string { return "user_github_tokens" }

type getGitHubTokenRow struct {
	AccessToken           []byte             `gorm:"column:access_token"`
	RefreshToken          []byte             `gorm:"column:refresh_token"`
	AccessTokenExpiresAt  pgtype.Timestamptz `gorm:"column:access_token_expires_at;type:timestamptz"`
	RefreshTokenExpiresAt pgtype.Timestamptz `gorm:"column:refresh_token_expires_at;type:timestamptz"`
	Scopes                pq.StringArray     `gorm:"column:scopes;type:text[]"`
	RevokedAt             pgtype.Timestamptz `gorm:"column:revoked_at;type:timestamptz"`
}

type saveGitHubTokenParams struct {
	Column1               pgtype.UUID
	AccessToken           []byte
	RefreshToken          []byte
	AccessTokenExpiresAt  pgtype.Timestamptz
	RefreshTokenExpiresAt pgtype.Timestamptz
	Scopes                pq.StringArray
}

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
