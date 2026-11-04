package search

import (
	"context"
	"fmt"
	db "gitdaily/api/internal/platform/postgres/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"log/slog"
	"time"
)

func textValue(s string) pgtype.Text { return pgtype.Text{String: s, Valid: true} }
func (s *Service) Refresh(ctx context.Context) error {
	sources, err := s.q.ListSearchSources(ctx)
	if err != nil {
		return err
	}
	versions, err := s.q.ListSearchDocumentVersions(ctx)
	if err != nil {
		return err
	}
	ready := map[string]bool{}
	for _, v := range versions {
		if v.EmbeddingModel.String == s.embed.Model() && v.PipelineVersion == Pipeline {
			ready[v.ProjectID+":"+v.ContentHash] = true
		}
	}
	for _, src := range sources {
		text, hash := document(src)
		if ready[src.ID+":"+hash] {
			continue
		}
		if err := s.q.EnqueueProjectSearchIndex(ctx, db.EnqueueProjectSearchIndexParams{ProjectID: src.ID, SearchText: text, ContentHash: hash, EmbeddingModel: s.embed.Model(), PipelineVersion: Pipeline}); err != nil {
			return err
		}
	}
	return nil
}
func (s *Service) ProcessBatch(ctx context.Context) (int, error) {
	jobs, err := s.q.ClaimProjectSearchIndexJobs(ctx, db.ClaimProjectSearchIndexJobsParams{Model: s.embed.Model(), Pipeline: Pipeline, BatchSize: 16})
	if err != nil || len(jobs) == 0 {
		return 0, err
	}
	inputs := make([]string, len(jobs))
	for i, j := range jobs {
		inputs[i] = j.SearchText
	}
	vectors, embedErr := s.embed.Embed(ctx, inputs)
	if embedErr != nil {
		for _, j := range jobs {
			delay := time.Duration(1<<min(int(j.Attempts), 8)) * time.Minute
			if err := s.q.MarkProjectSearchIndexFailed(ctx, db.MarkProjectSearchIndexFailedParams{ID: j.ID, Attempts: j.Attempts, RetryDelay: pgtype.Interval{Microseconds: delay.Microseconds(), Valid: true}, LastError: textValue(embedErr.Error())}); err != nil {
				return 0, err
			}
		}
		return 0, embedErr
	}
	for i, j := range jobs {
		if err := s.publish(ctx, j, vectors[i]); err != nil {
			return i, err
		}
	}
	return len(jobs), nil
}
func (s *Service) publish(ctx context.Context, job db.ClaimProjectSearchIndexJobsRow, vector []float32) error {
	if !validVector(vector) {
		return fmt.Errorf("invalid generated vector")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Serialize publication for a project, including different content versions.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('gitdaily:search:' || current_schema()), hashtext($1::text))", job.ProjectID); err != nil {
		return err
	}
	q := s.q.WithTx(tx)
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
	_, hash := document(db.ListSearchSourcesRow(src))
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
func (s *Service) IndexAll(ctx context.Context) error {
	if err := s.Refresh(ctx); err != nil {
		return err
	}
	total := 0
	for {
		n, err := s.ProcessBatch(ctx)
		if err != nil {
			return err
		}
		if n == 0 {
			slog.Info("search indexing finished", "processed", total)
			return nil
		}
		total += n
		slog.Info("search indexing progress", "processed", total)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}
func (s *Service) RunScheduler(ctx context.Context) {
	for {
		if err := s.IndexAll(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("search indexing incomplete", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Minute):
		}
	}
}
