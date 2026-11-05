package search

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

func (s *Service) Refresh(ctx context.Context) error {
	sources, err := s.store.Sources(ctx)
	if err != nil {
		return err
	}
	versions, err := s.store.Versions(ctx)
	if err != nil {
		return err
	}
	ready := map[string]bool{}
	for _, v := range versions {
		if v.EmbeddingModel == s.embed.Model() && v.PipelineVersion == Pipeline {
			ready[v.ProjectID+":"+v.ContentHash] = true
		}
	}
	for _, src := range sources {
		text, hash := document(src)
		if ready[src.ID+":"+hash] {
			continue
		}
		if err := s.store.Enqueue(ctx, IndexJob{ProjectID: src.ID, SearchText: text, ContentHash: hash, EmbeddingModel: s.embed.Model(), PipelineVersion: Pipeline}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ProcessBatch(ctx context.Context) (int, error) {
	jobs, err := s.store.Claim(ctx, s.embed.Model(), Pipeline, 16)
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
			if err := s.store.Fail(ctx, j, delay, embedErr.Error()); err != nil {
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

func (s *Service) publish(ctx context.Context, job IndexJob, vector []float32) error {
	if !validVector(vector) {
		return fmt.Errorf("invalid generated vector")
	}
	return s.store.Publish(ctx, job, vector)
}
