package projects

import (
	"context"
	"errors"
	"time"
)

type DescriptionStore interface {
	EnsureDescriptionJobs(context.Context) error
	ClaimDescriptionJobs(context.Context, int32) ([]DescriptionJob, error)
	MarkDescriptionReady(context.Context, string, int32, string) (bool, error)
	MarkDescriptionFailed(context.Context, string, int32, time.Duration, string) error
	MarkDescriptionSkipped(context.Context, string, int32, string) error
}

type DescriptionGenerator interface {
	Generate(context.Context, []DescriptionJob) (map[string]string, error)
}

type DescriptionCacheInvalidator interface {
	Invalidate(context.Context) error
}

type descriptionCacheGroup []DescriptionCacheInvalidator

func NewDescriptionCacheGroup(caches ...DescriptionCacheInvalidator) DescriptionCacheInvalidator {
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

type DescriptionService struct {
	store     DescriptionStore
	generator DescriptionGenerator
	cache     DescriptionCacheInvalidator
	batchSize int32
}

func NewDescriptionService(store DescriptionStore, generator DescriptionGenerator, cache DescriptionCacheInvalidator) *DescriptionService {
	return &DescriptionService{store: store, generator: generator, cache: cache, batchSize: 20}
}

func (s *DescriptionService) Configure(batchSize int32) {
	if batchSize > 0 {
		s.batchSize = batchSize
	}
}
