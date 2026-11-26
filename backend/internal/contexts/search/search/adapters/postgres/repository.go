package postgres

import (
	"context"
	"database/sql"
	"fmt"
	projecttasksdb "gitdaily/api/internal/process/projecttasks/adapters/postgres"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"

	application "gitdaily/api/internal/contexts/search/search/application"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"gorm.io/gorm"
)

type Repository struct {
	database *gorm.DB
	queries  *queries
}

func NewRepository(database *gorm.DB) *Repository {
	return &Repository{database: database, queries: newQueries(database)}
}

func textValue(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
func (r *Repository) Keywords(ctx context.Context, query string) ([]application.KeywordCandidate, error) {
	rows, err := r.queries.SearchKeywordCandidates(ctx, query)
	items := make([]application.KeywordCandidate, 0, len(rows))
	for _, v := range rows {
		items = append(items, application.KeywordCandidate(v))
	}
	return items, err
}

func (r *Repository) CountDocuments(ctx context.Context, model, pipeline string) (int64, error) {
	return r.queries.CountCurrentSearchDocuments(ctx, countCurrentSearchDocumentsParams{EmbeddingModel: textValue(model), PipelineVersion: pipeline})
}

func (r *Repository) Vectors(ctx context.Context, vector []float32, model, pipeline string) ([]application.VectorCandidate, error) {
	rows, err := r.queries.SearchVectorCandidates(ctx, searchVectorCandidatesParams{Embedding: VectorText(vector), Model: textValue(model), Pipeline: pipeline})
	items := make([]application.VectorCandidate, 0, len(rows))
	for _, v := range rows {
		items = append(items, application.VectorCandidate(v))
	}
	return items, err
}

func (r *Repository) Inspirations(ctx context.Context) ([]application.Inspiration, error) {
	rows, err := r.queries.ListActiveSearchInspirations(ctx)
	items := make([]application.Inspiration, 0, len(rows))
	for _, v := range rows {
		items = append(items, application.Inspiration{ID: v.ID, Label: v.Label, Query: v.SearchQuery, Lane: v.Lane, Position: v.Position, Highlighted: v.IsHighlighted})
	}
	return items, err
}

func sourceFromRow(v listSearchSourcesRow) application.Source {
	return application.Source{ID: v.ID, FullName: v.FullName, GithubDescription: v.GithubDescription, Language: v.Language.String, Topics: v.Topics, Readme: v.Readme}
}

func (r *Repository) Sources(ctx context.Context) ([]application.Source, error) {
	rows, err := r.queries.ListSearchSources(ctx)
	items := make([]application.Source, 0, len(rows))
	for _, v := range rows {
		items = append(items, sourceFromRow(v))
	}
	return items, err
}

func (r *Repository) Versions(ctx context.Context) ([]application.DocumentVersion, error) {
	rows, err := r.queries.ListSearchDocumentVersions(ctx)
	items := make([]application.DocumentVersion, 0, len(rows))
	for _, v := range rows {
		items = append(items, application.DocumentVersion{ProjectID: v.ProjectID, ContentHash: v.ContentHash, EmbeddingModel: v.EmbeddingModel.String, PipelineVersion: v.PipelineVersion})
	}
	return items, err
}

// Startup, daily reconciliation and manual indexing enqueue changed documents.
// Keep pending work, active leases and failure backoff intact across scans.
func (r *Repository) Enqueue(ctx context.Context, j application.IndexJob) error {
	return r.database.WithContext(ctx).Exec(`INSERT INTO project_tasks (project_id,task_type,status,next_run_at,requested_seq)
 VALUES (?,'search','pending',now(),1)
 ON CONFLICT (project_id,task_type) DO UPDATE SET status='pending',next_run_at=now(),
 requested_seq=project_tasks.requested_seq+1,updated_at=now()
 WHERE project_tasks.status NOT IN ('pending','processing','failed')`, j.ProjectID).Error
}
func (r *Repository) Release(ctx context.Context, claims []projecttasksapp.Claim) error {
	return projecttasksdb.NewRepository(r.database).Release(ctx, claims)
}
func (r *Repository) Claim(ctx context.Context, model, pipeline string, size int32) ([]application.IndexJob, error) {
	claims, err := projecttasksdb.NewRepository(r.database).Claim(ctx, projecttasksapp.Search, time.Now(), size, false)
	if err != nil {
		return nil, err
	}
	jobs := make([]application.IndexJob, 0, len(claims))
	ids := make([]string, len(claims))
	for i, c := range claims {
		ids[i] = c.ProjectID
	}
	sources, err := r.queries.ListSearchSourcesByIDs(ctx, ids)
	if err != nil {
		return nil, projecttasksapp.ReleaseAfterError(ctx, r, claims, err)
	}
	bySource := make(map[string]getSearchSourceRow, len(sources))
	for _, src := range sources {
		bySource[src.ID] = src
	}
	documents, err := r.queries.ListProjectSearchDocumentChecks(ctx, ids)
	if err != nil {
		return nil, projecttasksapp.ReleaseAfterError(ctx, r, claims, err)
	}
	byDocument := make(map[string]getProjectSearchDocumentRow, len(documents))
	for _, doc := range documents {
		byDocument[doc.ProjectID] = doc
	}
	for _, c := range claims {
		src, exists := bySource[c.ProjectID]
		if !exists {
			if err := projecttasksdb.NewRepository(r.database).Complete(ctx, c, projecttasksapp.Completion{Status: "skipped", Result: "excluded"}); err != nil {
				return nil, projecttasksapp.ReleaseAfterError(ctx, r, claims, err)
			}
			continue
		}
		text, hash := application.Document(sourceFromRow(listSearchSourcesRow(src)))
		// Content can change and revert between scanning and execution. Avoid paying for
		// a vector that already matches the canonical document.
		doc, hasDoc := byDocument[c.ProjectID]
		if hasDoc && doc.ContentHash == hash && doc.EmbeddingModel.String == model && doc.PipelineVersion == pipeline && doc.HasEmbedding {
			if err := projecttasksdb.NewRepository(r.database).Complete(ctx, c, projecttasksapp.Completion{Result: "unchanged"}); err != nil {
				return nil, projecttasksapp.ReleaseAfterError(ctx, r, claims, err)
			}
			continue
		}
		jobs = append(jobs, application.IndexJob{Claim: c, ProjectID: c.ProjectID, SearchText: text, ContentHash: hash, EmbeddingModel: model, PipelineVersion: pipeline, Attempts: c.FailureCount + 1})
	}
	return jobs, nil
}
func (r *Repository) Fail(ctx context.Context, j application.IndexJob, delay time.Duration, reason string) error {
	return projecttasksdb.NewRepository(r.database).Fail(ctx, j.Claim, time.Now().Add(delay), reason)
}

func (r *Repository) Publish(ctx context.Context, job application.IndexJob, vector []float32) error {
	if !application.ValidVector(vector) {
		return fmt.Errorf("invalid generated vector")
	}
	tx := r.database.WithContext(ctx).Begin()
	err := tx.Error
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var public bool
	if err := tx.Raw("SELECT visibility='public' FROM projects WHERE id=? FOR SHARE", job.ProjectID).Row().Scan(&public); err != nil {
		return err
	}
	if !public {
		return nil
	}
	tasks := projecttasksdb.NewRepository(tx)
	owned, err := tasks.Lock(ctx, job.Claim)
	if err != nil || !owned {
		return err
	}
	q := r.queries.WithTx(tx)
	src, err := q.GetSearchSource(ctx, job.ProjectID)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	_, hash := application.Document(sourceFromRow(listSearchSourcesRow(src)))
	if err == nil && hash == job.ContentHash {
		if err := q.UpsertProjectSearchDocument(ctx, upsertProjectSearchDocumentParams{ProjectID: job.ProjectID, SearchText: job.SearchText, Embedding: VectorText(vector), ContentHash: hash, EmbeddingModel: textValue(job.EmbeddingModel), PipelineVersion: job.PipelineVersion}); err != nil {
			return err
		}
	}
	if err != nil || hash != job.ContentHash {
		if err := tasks.Request(ctx, job.ProjectID, projecttasksapp.Search); err != nil {
			return err
		}
	}
	if err := tasks.Complete(ctx, job.Claim, projecttasksapp.Completion{Result: "ready"}); err != nil {
		return err
	}
	return tx.Commit().Error
}
