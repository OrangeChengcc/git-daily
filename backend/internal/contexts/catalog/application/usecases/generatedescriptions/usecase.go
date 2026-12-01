package generatedescriptions

import (
	"context"
	projecttasksapp "gitdaily/api/internal/scheduling/projecttasks/application"
	"time"
)

type Store interface {
	Release(context.Context, []projecttasksapp.Claim) error
	ClaimJobs(context.Context, int32) ([]Job, error)
	MarkDescriptionReady(context.Context, Job, string) (bool, error)
	MarkDescriptionFailed(context.Context, Job, time.Duration, string) error
	MarkDescriptionSkipped(context.Context, Job, string) error
}

type Generator interface {
	Generate(context.Context, []Job) (map[string]string, error)
}

type Cache interface {
	Invalidate(context.Context) error
}

type UseCase struct {
	store     Store
	generator Generator
	cache     Cache
	batchSize int32
}

func New(store Store, generator Generator, cache Cache) *UseCase {
	return &UseCase{store: store, generator: generator, cache: cache, batchSize: 20}
}

func (u *UseCase) Configure(batchSize int32) {
	if batchSize > 0 {
		u.batchSize = batchSize
	}
}
