package postgres

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type queries struct{ db *gorm.DB }

func newQueries(database *gorm.DB) *queries    { return &queries{db: database} }
func (q *queries) WithTx(tx *gorm.DB) *queries { return newQueries(tx) }
func rowError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return sql.ErrNoRows
	}
	return err
}

func (q *queries) CreateGitHubUser(ctx context.Context, arg createGitHubUserParams) (userRow, error) {
	row := userRow{GithubID: arg.GithubID, GithubLogin: arg.GithubLogin, DisplayName: arg.DisplayName, AvatarUrl: arg.AvatarUrl, RegistrationNumber: arg.RegistrationNumber}
	err := q.db.WithContext(ctx).Select("GithubID", "GithubLogin", "DisplayName", "AvatarUrl", "RegistrationNumber").Clauses(clause.Returning{}).Create(&row).Error
	return row, err
}

func (q *queries) GetUser(ctx context.Context, id pgtype.UUID) (userRow, error) {
	var row userRow
	err := q.db.WithContext(ctx).Where("id = ?", id).Take(&row).Error
	return row, rowError(err)
}

const lockRegistrations = `SELECT pg_advisory_xact_lock(734210, 1)
`

func (q *queries) LockRegistrations(ctx context.Context) error {
	return q.db.WithContext(ctx).Exec(lockRegistrations).Error
}

const nextRegistrationNumber = `SELECT (COALESCE(sum(new_registrations), 0) + 1)::bigint AS number
FROM site_daily_statistics
`

func (q *queries) NextRegistrationNumber(ctx context.Context) (int64, error) {
	row := q.db.WithContext(ctx).Raw(nextRegistrationNumber).Row()
	var number int64
	err := row.Scan(&number)
	return number, err
}

const recordSiteRegistration = `INSERT INTO site_daily_statistics (statistic_date, new_registrations)
VALUES ((now() AT TIME ZONE 'Asia/Shanghai')::date, 1)
ON CONFLICT (statistic_date) DO UPDATE
SET new_registrations = site_daily_statistics.new_registrations + 1
`

func (q *queries) RecordSiteRegistration(ctx context.Context) error {
	return q.db.WithContext(ctx).Exec(recordSiteRegistration).Error
}

func (q *queries) UpdateGitHubUser(ctx context.Context, arg updateGitHubUserParams) (userRow, error) {
	var row userRow
	result := q.db.WithContext(ctx).Model(&row).Where("github_id = ?", arg.GithubID).Clauses(clause.Returning{}).Updates(map[string]any{
		"github_login": arg.GithubLogin, "display_name": arg.DisplayName, "avatar_url": arg.AvatarUrl,
		"updated_at": gorm.Expr("now()"), "last_login_at": gorm.Expr("now()"),
	})
	if result.Error == nil && result.RowsAffected == 0 {
		return row, sql.ErrNoRows
	}
	return row, result.Error
}
