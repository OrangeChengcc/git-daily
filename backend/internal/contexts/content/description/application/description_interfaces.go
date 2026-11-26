package application

import (
	"context"
	"errors"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
	"time"
)

type DescriptionStore interface {
	Release(context.Context, []projecttasksapp.Claim) error
	ReconcileDescriptionInputs(context.Context) error
	ClaimDescriptionJobs(context.Context, int32) ([]DescriptionJob, error)
	MarkDescriptionReady(context.Context, DescriptionJob, string) (bool, error)
	MarkDescriptionFailed(context.Context, DescriptionJob, time.Duration, string) error
	MarkDescriptionSkipped(context.Context, DescriptionJob, string) error
}

type DescriptionGenerator interface {
	Generate(context.Context, []DescriptionJob) (map[string]string, error)
}

type DescriptionCacheInvalidator interface {
	Invalidate(context.Context) error
}

type descriptionCacheGroup []DescriptionCacheInvalidator

func NewCacheGroup(caches ...DescriptionCacheInvalidator) DescriptionCacheInvalidator {
	return descriptionCacheGroup(caches)
}

func (c descriptionCacheGroup) Invalidate(ctx context.Context) error {
	var errs []error
	for _, cache := range c {
		if cache == nil {
			continue
		}
		if err := cache.Invalidate(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

type Service struct {
	store     DescriptionStore
	generator DescriptionGenerator
	cache     DescriptionCacheInvalidator
	batchSize int32
}

func NewService(store DescriptionStore, generator DescriptionGenerator, cache DescriptionCacheInvalidator) *Service {
	return &Service{store: store, generator: generator, cache: cache, batchSize: 20}
}

func (s *Service) Configure(batchSize int32) {
	if batchSize > 0 {
		s.batchSize = batchSize
	}
}
