package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (q *queries) GetGitHubToken(ctx context.Context, dollar_1 pgtype.UUID) (getGitHubTokenRow, error) {
	var row userGithubTokenRow
	err := q.db.WithContext(ctx).Where("user_id = ?", dollar_1).Take(&row).Error
	return getGitHubTokenRow{AccessToken: row.AccessToken, RefreshToken: row.RefreshToken, AccessTokenExpiresAt: row.AccessTokenExpiresAt, RefreshTokenExpiresAt: row.RefreshTokenExpiresAt, Scopes: row.Scopes, RevokedAt: row.RevokedAt}, rowError(err)
}

func (q *queries) ListGitHubTokenUserIDs(ctx context.Context) ([]pgtype.UUID, error) {
	var rows []userGithubTokenRow
	err := q.db.WithContext(ctx).Select("user_id").Where("revoked_at IS NULL").Order("updated_at ASC").Order("user_id ASC").Find(&rows).Error
	items := make([]pgtype.UUID, 0, len(rows))
	for _, row := range rows {
		items = append(items, row.UserID)
	}
	return items, err
}

func (q *queries) RevokeGitHubToken(ctx context.Context, dollar_1 pgtype.UUID) error {
	return q.db.WithContext(ctx).Model(&userGithubTokenRow{}).Where("user_id = ?", dollar_1).
		Updates(map[string]any{"revoked_at": gorm.Expr("now()"), "updated_at": gorm.Expr("now()")}).Error
}

func (q *queries) SaveGitHubToken(ctx context.Context, arg saveGitHubTokenParams) error {
	return q.db.WithContext(ctx).Table("user_github_tokens").Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"access_token", "refresh_token", "access_token_expires_at", "refresh_token_expires_at", "scopes", "updated_at", "revoked_at"}),
	}).Create(map[string]any{
		"user_id": arg.Column1, "access_token": arg.AccessToken, "refresh_token": arg.RefreshToken,
		"access_token_expires_at": arg.AccessTokenExpiresAt, "refresh_token_expires_at": arg.RefreshTokenExpiresAt,
		"scopes": arg.Scopes, "updated_at": gorm.Expr("now()"), "revoked_at": nil,
	}).Error
}
