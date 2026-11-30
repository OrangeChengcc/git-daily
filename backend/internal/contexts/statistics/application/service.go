package application

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

type Service struct {
	store        Store
	deduplicator VisitDeduplicator
	cache        Cache
}

func NewService(store Store, deduplicator VisitDeduplicator, cache Cache) *Service {
	return &Service{store: store, deduplicator: deduplicator, cache: cache}
}

func (s *Service) Get(ctx context.Context) (Totals, error) {
	if s.cache != nil {
		if totals, ok := s.cache.Get(ctx); ok {
			return totals, nil
		}
	}
	totals, err := s.store.Get(ctx)
	if err != nil {
		return Totals{}, err
	}
	if s.cache != nil {
		s.cache.Set(ctx, totals)
	}
	return totals, nil
}

func (s *Service) RecordVisit(ctx context.Context, id string) (Totals, error) {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return Totals{}, ErrInvalidVisitID
	}
	if decoded, err := hex.DecodeString(strings.ReplaceAll(id, "-", "")); err != nil || len(decoded) != 16 {
		return Totals{}, ErrInvalidVisitID
	}
	claim, accepted, err := s.deduplicator.Acquire(ctx, id)
	if err != nil {
		return Totals{}, err
	}
	if !accepted {
		return s.Get(ctx)
	}
	if err := s.store.IncrementVisit(ctx); err != nil {
		var retryable *RetryableWriteError
		if errors.As(err, &retryable) {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = s.deduplicator.Release(cleanupCtx, claim)
		}
		return Totals{}, err
	}
	// The increment succeeded, so a failure while reading totals must retain the
	// claim and avoid counting the same visit again on an ambiguous retry.
	totals, err := s.store.Get(ctx)
	if err != nil {
		return Totals{}, err
	}
	if s.cache != nil {
		s.cache.Set(ctx, totals)
	}
	return totals, nil
}
