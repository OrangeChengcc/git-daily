package search

import (
	"context"
	"fmt"
	"time"

	db "gitdaily/api/internal/platform/postgres/sqlc"
	"gitdaily/api/internal/projects"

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

func textValue(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
func (r *Repository) Keywords(ctx context.Context, query string) ([]KeywordCandidate, error) {
	rows, err := r.queries.SearchKeywordCandidates(ctx, query)
	items := make([]KeywordCandidate, 0, len(rows))
	for _, v := range rows {
		items = append(items, KeywordCandidate(v))
	}
	return items, err
}

func (r *Repository) CountDocuments(ctx context.Context, model, pipeline string) (int64, error) {
	return r.queries.CountCurrentSearchDocuments(ctx, db.CountCurrentSearchDocumentsParams{EmbeddingModel: textValue(model), PipelineVersion: pipeline})
}

func (r *Repository) Vectors(ctx context.Context, vector []float32, model, pipeline string) ([]VectorCandidate, error) {
	rows, err := r.queries.SearchVectorCandidates(ctx, db.SearchVectorCandidatesParams{Embedding: vectorText(vector), Model: textValue(model), Pipeline: pipeline})
	items := make([]VectorCandidate, 0, len(rows))
	for _, v := range rows {
		items = append(items, VectorCandidate(v))
	}
	return items, err
}

func (r *Repository) Projects(ctx context.Context, ids []string) ([]projects.Project, error) {
	rows, err := r.queries.ListSearchResultProjects(ctx, ids)
	items := make([]projects.Project, 0, len(rows))
	for _, v := range rows {
		items = append(items, projects.FromCatalog(v))
	}
	return items, err
}

func (r *Repository) Inspirations(ctx context.Context) ([]Inspiration, error) {
	rows, err := r.queries.ListActiveSearchInspirations(ctx)
	items := make([]Inspiration, 0, len(rows))
	for _, v := range rows {
		items = append(items, Inspiration{v.ID, v.Label, v.SearchQuery, v.Lane, v.Position, v.IsHighlighted})
	}
	return items, err
}

func sourceFromRow(v db.ListSearchSourcesRow) Source {
	return Source{v.ID, v.FullName, v.GithubDescription, v.Description, v.Language.String, v.Topics, v.Tags, v.Aliases, v.Readme}
}

func (r *Repository) Sources(ctx context.Context) ([]Source, error) {
	rows, err := r.queries.ListSearchSources(ctx)
	items := make([]Source, 0, len(rows))
	for _, v := range rows {
		items = append(items, sourceFromRow(v))
	}
	return items, err
}

func (r *Repository) Versions(ctx context.Context) ([]DocumentVersion, error) {
	rows, err := r.queries.ListSearchDocumentVersions(ctx)
	items := make([]DocumentVersion, 0, len(rows))
	for _, v := range rows {
		items = append(items, DocumentVersion{v.ProjectID, v.ContentHash, v.EmbeddingModel.String, v.PipelineVersion})
	}
	return items, err
}

func (r *Repository) Enqueue(ctx context.Context, j IndexJob) error {
	return r.queries.EnqueueProjectSearchIndex(ctx, db.EnqueueProjectSearchIndexParams{ProjectID: j.ProjectID, SearchText: j.SearchText, ContentHash: j.ContentHash, EmbeddingModel: j.EmbeddingModel, PipelineVersion: j.PipelineVersion})
}

func (r *Repository) Claim(ctx context.Context, model, pipeline string, size int32) ([]IndexJob, error) {
	rows, err := r.queries.ClaimProjectSearchIndexJobs(ctx, db.ClaimProjectSearchIndexJobsParams{Model: model, Pipeline: pipeline, BatchSize: size})
	items := make([]IndexJob, 0, len(rows))
	for _, v := range rows {
		items = append(items, IndexJob(v))
	}
	return items, err
}

func (r *Repository) Fail(ctx context.Context, j IndexJob, delay time.Duration, reason string) error {
	return r.queries.MarkProjectSearchIndexFailed(ctx, db.MarkProjectSearchIndexFailedParams{ID: j.ID, Attempts: j.Attempts, RetryDelay: pgtype.Interval{Microseconds: delay.Microseconds(), Valid: true}, LastError: textValue(reason)})
}

func (r *Repository) Publish(ctx context.Context, job IndexJob, vector []float32) error {
	if !validVector(vector) {
		return fmt.Errorf("invalid generated vector")
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Serialize publication for a project, including different content versions.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('gitdaily:search:' || current_schema()), hashtext($1::text))", job.ProjectID); err != nil {
		return err
	}
	q := r.queries.WithTx(tx)
	if _, err := q.LockSearchIndexJob(ctx, db.LockSearchIndexJobParams{ID: job.ID, Attempts: job.Attempts}); err != nil {
		if err == pgx.ErrNoRows {
			return nil
		}
		return err
	}
	src, err := q.GetSearchSource(ctx, job.ProjectID)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	_, hash := document(sourceFromRow(db.ListSearchSourcesRow(src)))
	if err == nil && hash == job.ContentHash {
		if err := q.UpsertProjectSearchDocument(ctx, db.UpsertProjectSearchDocumentParams{ProjectID: job.ProjectID, SearchText: job.SearchText, Embedding: vectorText(vector), ContentHash: hash, EmbeddingModel: textValue(job.EmbeddingModel), PipelineVersion: job.PipelineVersion}); err != nil {
			return err
		}
	}
	// Obsolete source jobs are discarded; the next refresh enqueues the new source.
	if err := q.MarkProjectSearchIndexSucceeded(ctx, db.MarkProjectSearchIndexSucceededParams{ID: job.ID, Attempts: job.Attempts}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
