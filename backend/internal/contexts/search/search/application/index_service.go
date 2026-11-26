package application

import (
	"context"
	"fmt"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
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
		text, hash := Document(src)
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
	claims := make([]projecttasksapp.Claim, len(jobs))
	for i, j := range jobs {
		claims[i] = j.Claim
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.store.Release(releaseCtx, claims); err != nil {
			slog.Warn("release search tasks failed", "error", err)
		}
	}()
	inputs := make([]string, len(jobs))
	for i, j := range jobs {
		inputs[i] = j.SearchText
	}
	vectors, embedErr := s.embed.Embed(ctx, inputs)
	if embedErr != nil {
		for _, j := range jobs {
			delay := projecttasksapp.RetryDelay(projecttasksapp.Search, j.Attempts)
			if err := s.store.Fail(ctx, j, delay, embedErr.Error()); err != nil {
				return 0, err
			}
		}
		return 0, embedErr
	}
	if len(vectors) != len(jobs) {
		err := fmt.Errorf("embedding result count mismatch")
		for _, j := range jobs {
			_ = s.store.Fail(ctx, j, time.Minute, err.Error())
		}
		return 0, err
	}
	for i, j := range jobs {
		if err := s.PublishIndexJob(ctx, j, vectors[i]); err != nil {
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

func (s *Service) PublishIndexJob(ctx context.Context, job IndexJob, vector []float32) error {
	if !ValidVector(vector) {
		return fmt.Errorf("invalid generated vector")
	}
	return s.store.Publish(ctx, job, vector)
}
