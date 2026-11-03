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

func (r *Repository) ListCandidates(ctx context.Context) ([]db.ListReadmeCandidatesRow, error) {
	return r.queries.ListReadmeCandidates(ctx)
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
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	queries := r.queries.WithTx(tx)
	if err := queries.UpsertProjectReadme(ctx, db.UpsertProjectReadmeParams{
		ProjectID: projectID, SourceUrl: sourceURL, CommitSha: text(commitSHA), ContentHash: hash,
		Content: content, ContentBytes: int32(len([]byte(content))), Etag: pgtype.Text{}, FetchedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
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
	if err := queries.UpsertProjectReadmeSummary(ctx, db.UpsertProjectReadmeSummaryParams{ProjectID: projectID, ReadmeHash: hash}); err != nil {
		return err
	}
	if err := queries.EnqueueProjectReadmeSummary(ctx, db.EnqueueProjectReadmeSummaryParams{ProjectID: projectID, ReadmeHash: hash}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) Enqueue(ctx context.Context, projectID, hash string) error {
	return r.queries.EnqueueProjectReadmeSummary(ctx, db.EnqueueProjectReadmeSummaryParams{ProjectID: projectID, ReadmeHash: hash})
}

func (r *Repository) Claim(ctx context.Context, limit int32) ([]db.ClaimProjectReadmeSummaryJobsRow, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	jobs, err := r.queries.WithTx(tx).ClaimProjectReadmeSummaryJobs(ctx, limit)
	if err != nil {
		return nil, err
	}
	for _, job := range jobs {
		if _, err := tx.Exec(ctx, `UPDATE project_readme_summaries SET status='processing',updated_at=now() WHERE project_id=$1 AND readme_hash=$2`, job.ProjectID, job.ReadmeHash); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return jobs, nil
}

func (r *Repository) SaveSummary(ctx context.Context, job db.ClaimProjectReadmeSummaryJobsRow, summary, model string) error {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var currentHash string
	if err := tx.QueryRow(ctx, "SELECT content_hash FROM project_readmes WHERE project_id=$1 FOR UPDATE", job.ProjectID).Scan(&currentHash); err != nil {
		return err
	}
	if currentHash != job.ReadmeHash {
		return errors.New("README changed while summary was generated")
	}
	queries := r.queries.WithTx(tx)
	if err := queries.SaveProjectReadmeSummary(ctx, db.SaveProjectReadmeSummaryParams{
		ProjectID: job.ProjectID, ReadmeHash: job.ReadmeHash, Summary: text(summary), Model: text(model), PromptVersion: text(promptVersion), Attempts: job.Attempts,
	}); err != nil {
		return err
	}
	rows, err := queries.PublishProjectReadmeSummary(ctx, db.PublishProjectReadmeSummaryParams{ProjectID: job.ProjectID, ContentHash: job.ReadmeHash, Description: summary, GeneratorVersion: promptVersion})
	if err != nil {
		return err
	}
	if rows != 1 {
		return errors.New("README changed while summary was generated")
	}
	if err := queries.MarkProjectReadmeSummarySucceeded(ctx, job.ID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) Fail(ctx context.Context, jobID int64, attempts int32, err error) error {
	delay := time.Duration(1<<min(int(attempts), 6)) * time.Minute
	if markErr := r.queries.MarkProjectReadmeSummaryFailed(ctx, db.MarkProjectReadmeSummaryFailedParams{ID: jobID, Column2: pgtype.Interval{Microseconds: delay.Microseconds(), Valid: true}, LastError: text(err.Error())}); markErr != nil {
		return markErr
	}
	job, jobErr := r.queries.GetProjectReadmeSummaryJob(ctx, jobID)
	if jobErr != nil {
		return jobErr
	}
	return r.queries.MarkProjectReadmeSummaryStatusFailed(ctx, db.MarkProjectReadmeSummaryStatusFailedParams{ProjectID: job.ProjectID, Attempts: attempts, LastError: text(err.Error()), ReadmeHash: job.ReadmeHash})
}

func (r *Repository) Discard(ctx context.Context, jobID int64) error {
	return r.queries.MarkProjectReadmeSummarySucceeded(ctx, jobID)
}

func text(value string) pgtype.Text {
	if value == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}

const promptVersion = "readme-summary-v1"
