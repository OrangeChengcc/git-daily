package indexprojects

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gitdaily/api/internal/contexts/search/application/indexing"
	projecttasksapp "gitdaily/api/internal/scheduling/projecttasks/application"
)

type Store interface {
	Release(context.Context, []projecttasksapp.Claim) error
	Claim(context.Context, string, string, int32) ([]indexing.IndexJob, error)
	Fail(context.Context, indexing.IndexJob, time.Duration, string) error
	Publish(context.Context, indexing.IndexJob, []float32) error
}

type Embedder interface {
	Embed(context.Context, []string) ([][]float32, error)
	Model() string
}

type UseCase struct {
	store Store
	embed Embedder
}

func New(store Store, embed Embedder) *UseCase {
	return &UseCase{store: store, embed: embed}
}

func (u *UseCase) Execute(ctx context.Context) (int, error) {
	jobs, err := u.store.Claim(ctx, u.embed.Model(), indexing.Pipeline, 16)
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
		if err := u.store.Release(releaseCtx, claims); err != nil {
			slog.Warn("release search tasks failed", "error", err)
		}
	}()
	inputs := make([]string, len(jobs))
	for i, j := range jobs {
		inputs[i] = j.SearchText
	}
	vectors, embedErr := u.embed.Embed(ctx, inputs)
	if embedErr != nil {
		for _, j := range jobs {
			delay := projecttasksapp.RetryDelay(projecttasksapp.Search, j.Attempts)
			if err := u.store.Fail(ctx, j, delay, embedErr.Error()); err != nil {
				return 0, err
			}
		}
		return 0, embedErr
	}
	if len(vectors) != len(jobs) {
		err := fmt.Errorf("embedding result count mismatch")
		for _, j := range jobs {
			_ = u.store.Fail(ctx, j, time.Minute, err.Error())
		}
		return 0, err
	}
	for i, j := range jobs {
		if err := u.Publish(ctx, j, vectors[i]); err != nil {
			return i, err
		}
	}
	return len(jobs), nil
}

func (u *UseCase) Publish(ctx context.Context, job indexing.IndexJob, vector []float32) error {
	if !indexing.ValidVector(vector) {
		return fmt.Errorf("invalid generated vector")
	}
	return u.store.Publish(ctx, job, vector)
}
