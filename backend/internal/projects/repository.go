package projects

import (
	"context"
	"errors"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool          *pgxpool.Pool
	queries       *db.Queries
	checkInterval time.Duration
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: db.New(pool), checkInterval: 24 * time.Hour}
}

func (r *Repository) ListProjects(ctx context.Context) ([]ProjectRecord, error) {
	rows, err := r.queries.ListProjects(ctx)
	items := make([]ProjectRecord, 0, len(rows))
	for _, v := range rows {
		items = append(items, ProjectRecord{Project: projectFromRow(v), SyncFailed: v.SyncFailed})
	}
	return items, err
}

func (r *Repository) ListTags(ctx context.Context) ([]string, error) {
	return r.queries.ListTags(ctx)
}

func (r *Repository) MarkSyncFailed(ctx context.Context, id string) error {
	_, err := r.RecordSyncFailure(ctx, id, time.Now(), time.Now().Add(time.Hour))
	return err
}

func (r *Repository) ConfigureCheckInterval(interval time.Duration) { r.checkInterval = interval }

func (r *Repository) Save(ctx context.Context, id string, repo github.Repository) error {
	// Star-list payloads can omit full-detail fields. New projects may show a
	// preview, but stay due for their first complete metadata check.
	if repo.SubscribersCount == nil {
		tx, err := r.pool.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		var synced pgtype.Timestamptz
		if err := tx.QueryRow(ctx, "SELECT synced_at FROM projects WHERE id=$1 FOR UPDATE", id).Scan(&synced); err != nil {
			return err
		}
		if synced.Valid {
			return nil
		}
		if _, err := r.queries.WithTx(tx).SaveGitHubMetadata(ctx, githubMetadataParams(id, repo)); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	now := time.Now()
	_, err := r.SaveChecked(ctx, id, repo, now, now.Add(r.checkInterval))
	return err
}

func githubMetadataParams(id string, repo github.Repository) db.SaveGitHubMetadataParams {
	var login, avatar *string
	if repo.Owner != nil {
		login, avatar = &repo.Owner.Login, &repo.Owner.AvatarURL
	}
	return db.SaveGitHubMetadataParams{
		ID: id, GithubID: number(repo.ID), GithubDescription: text(repo.Description),
		Language: text(repo.Language), Stars: optionalNumber(repo.Stars), Forks: optionalNumber(repo.Forks),
		GithubCreatedAt: timestamp(repo.CreatedAt), GithubUpdatedAt: timestamp(repo.UpdatedAt),
		PushedAt: timestamp(repo.PushedAt), OpenIssues: number(repo.OpenIssues),
		DefaultBranch: text(&repo.DefaultBranch), Topics: repo.Topics, Homepage: text(repo.Homepage), Archived: repo.Archived,
		GithubName: text(&repo.Name), GithubFullName: text(&repo.FullName), HtmlUrl: text(&repo.HTMLURL),
		SubscribersCount: optionalNumber(repo.SubscribersCount), Disabled: repo.Disabled, Visibility: text(&repo.Visibility),
		IsFork: repo.Fork, IsTemplate: repo.IsTemplate, CloneUrl: text(&repo.CloneURL), SshUrl: text(&repo.SSHURL),
		OwnerLogin: text(login), OwnerAvatarUrl: text(avatar), License: text(licenseLabel(repo.License)),
	}
}

func licenseLabel(license *github.License) *string {
	if license == nil {
		return nil
	}
	value := license.SPDXID
	if value == "" || value == "NOASSERTION" {
		value = license.Name
	}
	if value == "" {
		return nil
	}
	return &value
}

// The lock is held on a dedicated connection and scoped to the database schema.
// Instances using the same schema coordinate; isolated test schemas stay independent.
func (r *Repository) TrySyncLock(ctx context.Context) (func(), bool, error) {
	return r.trySyncLock(ctx, 714203501)
}

func (r *Repository) trySyncLock(ctx context.Context, lockID int64) (func(), bool, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	var acquired bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtext(current_schema()), $1::integer)", lockID).Scan(&acquired); err != nil {
		conn.Release()
		return nil, false, err
	}
	if !acquired {
		conn.Release()
		return nil, false, nil
	}
	return func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var unlocked bool
		err := conn.QueryRow(releaseCtx, "SELECT pg_advisory_unlock(hashtext(current_schema()), $1::integer)", lockID).Scan(&unlocked)
		// Never return a still-locked session to the pool after an unlock failure.
		if err != nil || !unlocked {
			_ = conn.Conn().Close(releaseCtx)
		}
		conn.Release()
	}, true, nil
}

func number(n int64) pgtype.Int8 { return pgtype.Int8{Int64: n, Valid: true} }
func optionalNumber(n *int64) pgtype.Int8 {
	if n == nil {
		return pgtype.Int8{}
	}
	return number(*n)
}

func text(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: !t.IsZero()}
}

func timePointer(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func intPointer(n pgtype.Int8) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}

func textPointer(s pgtype.Text) *string {
	if !s.Valid {
		return nil
	}
	return &s.String
}

func projectFromRow(row db.ProjectCatalog) Project {
	language := "未指定语言"
	if row.Language.Valid && row.Language.String != "" {
		language = row.Language.String
	}
	topics := row.Topics
	if topics == nil {
		topics = []string{}
	}
	tags := append([]string{}, row.Tags...)
	category := "未分类"
	if len(tags) > 0 {
		category = tags[0]
	}
	p := Project{
		ID: row.ID, Description: row.Description, Category: category, Tags: tags,
		Language: language, Stars: intPointer(row.Stars), Forks: intPointer(row.Forks),
		GitHubDescription: textPointer(row.GithubDescription), License: textPointer(row.License),
		CreatedAt: timePointer(row.GithubCreatedAt), UpdatedAt: timePointer(row.GithubUpdatedAt),
		PushedAt: timePointer(row.PushedAt), SyncedAt: timePointer(row.SyncedAt),
		OpenIssues: intPointer(row.OpenIssues), DefaultBranch: row.DefaultBranch.String,
		Topics: topics, Homepage: textPointer(row.Homepage), Archived: row.Archived,
		DataAvailable: row.SyncedAt.Valid && row.Stars.Valid,
		GitHubID:      intPointer(row.GithubID), GitHubName: textPointer(row.GithubName), FullName: textPointer(row.GithubFullName),
		HTMLURL: textPointer(row.HtmlUrl), SubscribersCount: intPointer(row.SubscribersCount),
		Disabled: row.Disabled, Visibility: textPointer(row.Visibility), Fork: row.IsFork, IsTemplate: row.IsTemplate,
		CloneURL: textPointer(row.CloneUrl), SSHURL: textPointer(row.SshUrl),
	}
	if row.OwnerLogin.Valid || row.OwnerAvatarUrl.Valid {
		p.Owner = &Owner{Login: row.OwnerLogin.String, AvatarURL: row.OwnerAvatarUrl.String}
	}
	return p
}

// GetProject resolves both the stable application ID and the current GitHub path.
func (r *Repository) GetProject(ctx context.Context, path string) (Project, error) {
	row, err := r.queries.GetProjectByPath(ctx, path)
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, err
	}
	return projectFromRow(row), nil
}
