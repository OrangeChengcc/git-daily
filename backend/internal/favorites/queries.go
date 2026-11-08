package favorites

import (
	"context"
	"database/sql"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type queries struct{ db *gorm.DB }

func newQueries(database *gorm.DB) *queries    { return &queries{db: database} }
func (q *queries) WithTx(tx *gorm.DB) *queries { return newQueries(tx) }

func (q *queries) AddUserFavorite(ctx context.Context, arg addUserFavoriteParams) error {
	return q.db.WithContext(ctx).Table("user_favorites").Clauses(clause.OnConflict{DoNothing: true}).Create(map[string]any{
		"user_id": arg.UserID, "project_id": arg.ProjectID, "created_at": gorm.Expr("now()"),
		"github_starred_at": gorm.Expr("now()"), "last_github_seen_at": gorm.Expr("now()"),
	}).Error
}

func (q *queries) AddUserFavoriteWithStarredAt(ctx context.Context, arg addUserFavoriteWithStarredAtParams) error {
	return q.db.WithContext(ctx).Table("user_favorites").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "project_id"}},
		DoUpdates: clause.Assignments(map[string]any{"github_starred_at": arg.StarredAt, "last_github_seen_at": gorm.Expr("now()")}),
	}).Create(map[string]any{
		"user_id": arg.UserID, "project_id": arg.ProjectID, "created_at": gorm.Expr("COALESCE(?, now())", arg.StarredAt),
		"github_starred_at": arg.StarredAt, "last_github_seen_at": gorm.Expr("now()"),
	}).Error
}

func (q *queries) AddUserFavoritesWithStarredAt(ctx context.Context, rows []userFavoriteRow) error {
	if len(rows) == 0 {
		return nil
	}
	return q.db.WithContext(ctx).Table("user_favorites").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "project_id"}},
		DoUpdates: clause.Assignments(map[string]any{"github_starred_at": gorm.Expr("EXCLUDED.github_starred_at"), "last_github_seen_at": gorm.Expr("EXCLUDED.last_github_seen_at")}),
	}).Create(&rows).Error
}

const findProjectIDForGitHubStar = `SELECT id
FROM projects
WHERE github_id = (@p1)::bigint
   OR (github_id IS NULL AND lower(COALESCE(NULLIF(github_full_name,''),id)) = lower((@p2)::text))
ORDER BY (github_id = (@p1)::bigint) DESC NULLS LAST
LIMIT 1
`

func (q *queries) FindProjectIDForGitHubStar(ctx context.Context, arg findProjectIDForGitHubStarParams) (string, error) {
	row := q.db.WithContext(ctx).Raw(findProjectIDForGitHubStar, sql.Named("p1", arg.GithubID), sql.Named("p2", arg.RepositoryPath)).Row()
	var id string
	err := row.Scan(&id)
	return id, err
}

func (q *queries) FindFavoriteProjectMatches(ctx context.Context, githubIDs []int64, paths []string) ([]favoriteProjectMatchRow, error) {
	query := q.db.WithContext(ctx).Table("projects").Select("id, github_id, COALESCE(NULLIF(github_full_name, ''), id) AS repository")
	if len(githubIDs) > 0 {
		query = query.Where("github_id IN ?", githubIDs)
	}
	if len(paths) > 0 {
		lowerPaths := make([]string, len(paths))
		for i, path := range paths {
			lowerPaths[i] = strings.ToLower(path)
		}
		condition := "github_id IS NULL AND lower(COALESCE(NULLIF(github_full_name, ''), id)) IN ?"
		if len(githubIDs) > 0 {
			query = query.Or(condition, lowerPaths)
		} else {
			query = query.Where(condition, lowerPaths)
		}
	}
	var rows []favoriteProjectMatchRow
	return rows, query.Scan(&rows).Error
}

const gitHubPathForProject = `SELECT COALESCE(NULLIF(github_full_name, ''), id)
FROM projects
WHERE visibility='public' AND id = (@p1)
`

func (q *queries) GitHubPathForProject(ctx context.Context, projectID string) (string, error) {
	row := q.db.WithContext(ctx).Raw(gitHubPathForProject, sql.Named("p1", projectID)).Row()
	var id string
	err := row.Scan(&id)
	return id, err
}

func (q *queries) InsertFavoriteProject(ctx context.Context, arg insertFavoriteProjectParams) error {
	return q.db.WithContext(ctx).Table("projects").Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoNothing: true}).Create(map[string]any{
		"id": arg.ID, "github_id": arg.GithubID, "github_name": arg.GithubName, "github_full_name": arg.GithubFullName,
	}).Error
}

func (q *queries) ListUserFavoriteProjectIDs(ctx context.Context, userID pgtype.UUID) ([]string, error) {
	var items []string
	err := q.db.WithContext(ctx).Model(&userFavoriteRow{}).Where("user_id = ? AND EXISTS (SELECT 1 FROM projects p WHERE p.id=user_favorites.project_id AND p.visibility='public')", userID).
		Order("COALESCE(github_starred_at, created_at) DESC").Order("project_id ASC").Pluck("project_id", &items).Error
	return items, err
}

func (q *queries) MarkFavoriteGitHubSeen(ctx context.Context, arg markFavoriteGitHubSeenParams) error {
	return q.db.WithContext(ctx).Model(&userFavoriteRow{}).Where("user_id = ? AND project_id = ?", arg.UserID, arg.ProjectID).
		Update("last_github_seen_at", gorm.Expr("now()")).Error
}

func (q *queries) ProjectExists(ctx context.Context, projectID string) (bool, error) {
	var count int64
	err := q.db.WithContext(ctx).Table("projects").Where("visibility = 'public' AND id = ?", projectID).Count(&count).Error
	return count > 0, err
}

func (q *queries) RemoveMissingGitHubFavorites(ctx context.Context, arg removeMissingGitHubFavoritesParams) error {
	return q.db.WithContext(ctx).Where("user_id = ? AND github_starred_at IS NOT NULL AND COALESCE(last_github_seen_at, to_timestamp(0)) < ?", arg.UserID, arg.SyncStartedAt).Delete(&userFavoriteRow{}).Error
}

func (q *queries) RemoveUserFavorite(ctx context.Context, arg removeUserFavoriteParams) error {
	return q.db.WithContext(ctx).Where("user_id = ? AND project_id = ?", arg.UserID, arg.ProjectID).Delete(&userFavoriteRow{}).Error
}
