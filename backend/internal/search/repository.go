package search

import (
	"context"
	"database/sql"
	"fmt"
	"gitdaily/api/internal/projecttasks"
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
func (r *Repository) Keywords(ctx context.Context, query string) ([]KeywordCandidate, error) {
	rows, err := r.queries.SearchKeywordCandidates(ctx, query)
	items := make([]KeywordCandidate, 0, len(rows))
	for _, v := range rows {
		items = append(items, KeywordCandidate(v))
	}
	return items, err
}

func (r *Repository) CountDocuments(ctx context.Context, model, pipeline string) (int64, error) {
	return r.queries.CountCurrentSearchDocuments(ctx, countCurrentSearchDocumentsParams{EmbeddingModel: textValue(model), PipelineVersion: pipeline})
}

func (r *Repository) Vectors(ctx context.Context, vector []float32, model, pipeline string) ([]VectorCandidate, error) {
	rows, err := r.queries.SearchVectorCandidates(ctx, searchVectorCandidatesParams{Embedding: vectorText(vector), Model: textValue(model), Pipeline: pipeline})
	items := make([]VectorCandidate, 0, len(rows))
	for _, v := range rows {
		items = append(items, VectorCandidate(v))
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

func sourceFromRow(v listSearchSourcesRow) Source {
	return Source{v.ID, v.FullName, v.GithubDescription, v.Language.String, v.Topics, v.Readme}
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

// Startup, daily reconciliation and manual indexing enqueue changed documents.
// Keep pending work, active leases and failure backoff intact across scans.
func (r *Repository) Enqueue(ctx context.Context, j IndexJob) error {
	return r.database.WithContext(ctx).Exec(`INSERT INTO project_tasks (project_id,task_type,status,next_run_at,requested_seq)
 VALUES (?,'search','pending',now(),1)
 ON CONFLICT (project_id,task_type) DO UPDATE SET status='pending',next_run_at=now(),
 requested_seq=project_tasks.requested_seq+1,updated_at=now()
 WHERE project_tasks.status NOT IN ('pending','processing','failed')`, j.ProjectID).Error
}
func (r *Repository) Release(ctx context.Context, claims []projecttasks.Claim) error {
	return projecttasks.NewRepository(r.database).Release(ctx, claims)
}
func (r *Repository) Claim(ctx context.Context, model, pipeline string, size int32) ([]IndexJob, error) {
	claims, err := projecttasks.NewRepository(r.database).Claim(ctx, projecttasks.Search, time.Now(), size, false)
	if err != nil {
		return nil, err
	}
	jobs := make([]IndexJob, 0, len(claims))
	ids := make([]string, len(claims))
	for i, c := range claims {
		ids[i] = c.ProjectID
	}
	sources, err := r.queries.ListSearchSourcesByIDs(ctx, ids)
	if err != nil {
		return nil, projecttasks.ReleaseAfterError(ctx, r, claims, err)
	}
	bySource := make(map[string]getSearchSourceRow, len(sources))
	for _, src := range sources {
		bySource[src.ID] = src
	}
	documents, err := r.queries.ListProjectSearchDocumentChecks(ctx, ids)
	if err != nil {
		return nil, projecttasks.ReleaseAfterError(ctx, r, claims, err)
	}
	byDocument := make(map[string]getProjectSearchDocumentRow, len(documents))
	for _, doc := range documents {
		byDocument[doc.ProjectID] = doc
	}
	for _, c := range claims {
		src, exists := bySource[c.ProjectID]
		if !exists {
			if err := projecttasks.NewRepository(r.database).Complete(ctx, c, projecttasks.Completion{Status: "skipped", Result: "excluded"}); err != nil {
				return nil, projecttasks.ReleaseAfterError(ctx, r, claims, err)
			}
			continue
		}
		text, hash := document(sourceFromRow(listSearchSourcesRow(src)))
		// Content can change and revert between scanning and execution. Avoid paying for
		// a vector that already matches the canonical document.
		doc, hasDoc := byDocument[c.ProjectID]
		if hasDoc && doc.ContentHash == hash && doc.EmbeddingModel.String == model && doc.PipelineVersion == pipeline && doc.HasEmbedding {
			if err := projecttasks.NewRepository(r.database).Complete(ctx, c, projecttasks.Completion{Result: "unchanged"}); err != nil {
				return nil, projecttasks.ReleaseAfterError(ctx, r, claims, err)
			}
			continue
		}
		jobs = append(jobs, IndexJob{Claim: c, ProjectID: c.ProjectID, SearchText: text, ContentHash: hash, EmbeddingModel: model, PipelineVersion: pipeline, Attempts: c.FailureCount + 1})
	}
	return jobs, nil
}
func (r *Repository) Fail(ctx context.Context, j IndexJob, delay time.Duration, reason string) error {
	return projecttasks.NewRepository(r.database).Fail(ctx, j.Claim, time.Now().Add(delay), reason)
}

func (r *Repository) Publish(ctx context.Context, job IndexJob, vector []float32) error {
	if !validVector(vector) {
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
	tasks := projecttasks.NewRepository(tx)
	owned, err := tasks.Lock(ctx, job.Claim)
	if err != nil || !owned {
		return err
	}
	q := r.queries.WithTx(tx)
	src, err := q.GetSearchSource(ctx, job.ProjectID)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	_, hash := document(sourceFromRow(listSearchSourcesRow(src)))
	if err == nil && hash == job.ContentHash {
		if err := q.UpsertProjectSearchDocument(ctx, upsertProjectSearchDocumentParams{ProjectID: job.ProjectID, SearchText: job.SearchText, Embedding: vectorText(vector), ContentHash: hash, EmbeddingModel: textValue(job.EmbeddingModel), PipelineVersion: job.PipelineVersion}); err != nil {
			return err
		}
	}
	if err != nil || hash != job.ContentHash {
		if err := tasks.Request(ctx, job.ProjectID, projecttasks.Search); err != nil {
			return err
		}
	}
	if err := tasks.Complete(ctx, job.Claim, projecttasks.Completion{Result: "ready"}); err != nil {
		return err
	}
	return tx.Commit().Error
}
