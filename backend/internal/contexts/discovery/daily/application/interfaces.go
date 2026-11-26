package application

import (
	"context"
	domain "gitdaily/api/internal/contexts/discovery/daily/domain"
)

type Store interface {
	ReadDaily(context.Context, string) (DailyResult, error)
	PublicProjectIDs(context.Context, []string) ([]string, error)
	PublishDaily(context.Context, string, func([]domain.DailyCandidate) []string) (DailyGenerationResult, error)
}

type Cache interface {
	Get(context.Context, string) (DailyResult, string, error)
	Set(context.Context, DailyResult, string) error
	Invalidate(context.Context, string) error
}
