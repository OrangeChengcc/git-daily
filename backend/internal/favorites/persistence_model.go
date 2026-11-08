package favorites

import (
	"github.com/jackc/pgx/v5/pgtype"
)

type userFavoriteRow struct {
	UserID           pgtype.UUID        `gorm:"column:user_id;type:uuid;primaryKey"`
	ProjectID        string             `gorm:"column:project_id;primaryKey"`
	CreatedAt        pgtype.Timestamptz `gorm:"column:created_at;type:timestamptz;autoCreateTime:false;autoUpdateTime:false"`
	GithubStarredAt  pgtype.Timestamptz `gorm:"column:github_starred_at;type:timestamptz"`
	LastGithubSeenAt pgtype.Timestamptz `gorm:"column:last_github_seen_at;type:timestamptz"`
}

func (userFavoriteRow) TableName() string { return "user_favorites" }

type addUserFavoriteParams struct {
	UserID    pgtype.UUID
	ProjectID string
}

type addUserFavoriteWithStarredAtParams struct {
	UserID    pgtype.UUID
	ProjectID string
	StarredAt pgtype.Timestamptz
}

type findProjectIDForGitHubStarParams struct {
	GithubID       int64
	RepositoryPath string
}

type insertFavoriteProjectParams struct {
	ID             string
	GithubID       pgtype.Int8
	GithubName     pgtype.Text
	GithubFullName pgtype.Text
}

type markFavoriteGitHubSeenParams struct {
	UserID    pgtype.UUID
	ProjectID string
}

type removeMissingGitHubFavoritesParams struct {
	UserID        pgtype.UUID
	SyncStartedAt pgtype.Timestamptz
}

type removeUserFavoriteParams struct {
	UserID    pgtype.UUID
	ProjectID string
}

type favoriteProjectMatchRow struct {
	ID         string      `gorm:"column:id"`
	GithubID   pgtype.Int8 `gorm:"column:github_id;type:bigint"`
	Repository string      `gorm:"column:repository"`
}
