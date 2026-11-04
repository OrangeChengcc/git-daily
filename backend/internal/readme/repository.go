package readme

import (
	"context"
	"errors"
	"time"

	db "gitdaily/api/internal/platform/postgres/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool    *pgxpool.Pool
	queries *db.Queries
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: db.New(pool)}
}

func (r *Repository) Get(ctx context.Context, projectID string) (db.ProjectReadme, error) {
	return r.queries.GetProjectReadme(ctx, projectID)
}

func (r *Repository) ListMedia(ctx context.Context, projectID string) ([]db.ListCurrentProjectReadmeMediaRow, error) {
	items, err := r.queries.ListCurrentProjectReadmeMedia(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []db.ListCurrentProjectReadmeMediaRow{}
	}
	return items, nil
}

func (r *Repository) Save(ctx context.Context, projectID, sourceURL, commitSHA, hash, content string, media []Media) error {
	rendered, err := RenderHTML(content, sourceURL)
	if err != nil {
		return err
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	queries := r.queries.WithTx(tx)
	if err := saveSnapshot(ctx, queries, projectID, sourceURL, commitSHA, hash, content, rendered, media); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func saveSnapshot(ctx context.Context, queries *db.Queries, projectID, sourceURL, commitSHA, hash, content, rendered string, media []Media) error {
	if err := queries.UpsertProjectReadme(ctx, db.UpsertProjectReadmeParams{
		ProjectID: projectID, SourceUrl: sourceURL, CommitSha: text(commitSHA), ContentHash: hash,
		Content: content, ContentBytes: int32(len([]byte(content))), Etag: pgtype.Text{}, FetchedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
	}); err != nil {
		return err
	}
	if err := queries.UpsertProjectReadmeRender(ctx, db.UpsertProjectReadmeRenderParams{
		ProjectID: projectID, ReadmeHash: hash, SourceUrl: sourceURL, RendererVersion: rendererVersion, Html: rendered,
	}); err != nil {
		return err
	}
	if err := queries.DeleteProjectReadmeMedia(ctx, projectID); err != nil {
		return err
	}
	for index, item := range media {
		if err := queries.InsertProjectReadmeMedia(ctx, db.InsertProjectReadmeMediaParams{
			ProjectID: projectID, ReadmeHash: hash, Position: int32(index), Kind: item.Kind, Url: item.URL,
			AltText: text(item.AltText), Title: text(item.Title), Recommended: item.Recommended,
		}); err != nil {
			return err
		}
	}
	return nil
}

// SaveChecked publishes the snapshot and its seven-day schedule atomically.
// Identical input and render version only change sync state, not content rows.
func (r *Repository) SaveChecked(ctx context.Context, projectID, sourceURL, commitSHA, hash, content string, checkedAt, nextCheckAt time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	queries := r.queries.WithTx(tx)
	existing, err := queries.GetProjectReadmeDetail(ctx, db.GetProjectReadmeDetailParams{ProjectID: projectID, RendererVersion: rendererVersion})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if err != nil || existing.ContentHash != hash || existing.SourceUrl != sourceURL || !existing.Html.Valid {
		rendered, err := RenderHTML(content, sourceURL)
		if err != nil {
			return err
		}
		if err := saveSnapshot(ctx, queries, projectID, sourceURL, commitSHA, hash, content, rendered, MediaFromHTML(rendered)); err != nil {
			return err
		}
	}
	if err := queries.CompleteReadmeCheck(ctx, db.CompleteReadmeCheckParams{
		ProjectID: projectID, Status: "ready", CheckedAt: dateTime(checkedAt), NextCheckAt: dateTime(nextCheckAt),
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// A dedicated, schema-scoped session lock serializes README workers across
// instances without blocking repository metadata sync or holding a transaction
// open during GitHub requests.
func (r *Repository) tryLock(ctx context.Context, lockID int32) (func(), bool, error) {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return nil, false, err
	}
	var acquired bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtext(current_schema()), $1)", lockID).Scan(&acquired); err != nil || !acquired {
		conn.Release()
		return nil, false, err
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		var released bool
		if err := conn.QueryRow(ctx, "SELECT pg_advisory_unlock(hashtext(current_schema()), $1)", lockID).Scan(&released); err != nil || !released {
			_ = conn.Conn().Close(ctx)
		}
		conn.Release()
	}, true, nil
}

func dateTime(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: true}
}

// SaveRender locks the README snapshot before publishing a background render.
// A concurrent sync may have changed its text or commit while it was rendered.
func (r *Repository) SaveRender(ctx context.Context, candidate db.ListReadmeRenderCandidatesRow, rendered string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	queries := r.queries.WithTx(tx)
	current, err := queries.LockProjectReadme(ctx, candidate.ProjectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if current.ContentHash != candidate.ContentHash || current.SourceUrl != candidate.SourceUrl {
		return nil
	}
	if err := queries.UpsertProjectReadmeRender(ctx, db.UpsertProjectReadmeRenderParams{
		ProjectID: candidate.ProjectID, ReadmeHash: candidate.ContentHash, SourceUrl: candidate.SourceUrl,
		RendererVersion: rendererVersion, Html: rendered,
	}); err != nil {
		return err
	}
	// Media API follows the filtered HTML too, including version-only rebuilds.
	if err := queries.DeleteProjectReadmeMedia(ctx, candidate.ProjectID); err != nil {
		return err
	}
	for position, item := range MediaFromHTML(rendered) {
		if err := queries.InsertProjectReadmeMedia(ctx, db.InsertProjectReadmeMediaParams{
			ProjectID: candidate.ProjectID, ReadmeHash: candidate.ContentHash, Position: int32(position),
			Kind: item.Kind, Url: item.URL, AltText: text(item.AltText), Title: text(item.Title), Recommended: item.Recommended,
		}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func text(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}
