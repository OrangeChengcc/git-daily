package postgres

import (
	"github.com/jackc/pgx/v5/pgtype"

	platformpostgres "gitdaily/api/internal/platform/postgres"
)

type userGithubTokenRow struct {
	UserID                pgtype.UUID                  `gorm:"column:user_id;type:uuid;primaryKey"`
	AccessToken           []byte                       `gorm:"column:access_token"`
	RefreshToken          []byte                       `gorm:"column:refresh_token"`
	AccessTokenExpiresAt  pgtype.Timestamptz           `gorm:"column:access_token_expires_at;type:timestamptz"`
	RefreshTokenExpiresAt pgtype.Timestamptz           `gorm:"column:refresh_token_expires_at;type:timestamptz"`
	Scopes                platformpostgres.StringArray `gorm:"column:scopes;type:text[]"`
	UpdatedAt             pgtype.Timestamptz           `gorm:"column:updated_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
	RevokedAt             pgtype.Timestamptz           `gorm:"column:revoked_at;type:timestamptz"`
}

func (userGithubTokenRow) TableName() string { return "user_github_tokens" }

type getGitHubTokenRow struct {
	AccessToken           []byte                       `gorm:"column:access_token"`
	RefreshToken          []byte                       `gorm:"column:refresh_token"`
	AccessTokenExpiresAt  pgtype.Timestamptz           `gorm:"column:access_token_expires_at;type:timestamptz"`
	RefreshTokenExpiresAt pgtype.Timestamptz           `gorm:"column:refresh_token_expires_at;type:timestamptz"`
	Scopes                platformpostgres.StringArray `gorm:"column:scopes;type:text[]"`
	RevokedAt             pgtype.Timestamptz           `gorm:"column:revoked_at;type:timestamptz"`
}

type saveGitHubTokenParams struct {
	Column1               pgtype.UUID
	AccessToken           []byte
	RefreshToken          []byte
	AccessTokenExpiresAt  pgtype.Timestamptz
	RefreshTokenExpiresAt pgtype.Timestamptz
	Scopes                platformpostgres.StringArray
}
