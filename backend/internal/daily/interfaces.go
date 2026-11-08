package daily

import "context"

type Store interface {
	ReadDaily(context.Context, string) (DailyResult, error)
	PublicProjectIDs(context.Context, []string) ([]string, error)
	PublishDaily(context.Context, string, func([]DailyCandidate) []string) (DailyGenerationResult, error)
}

type Cache interface {
	Get(context.Context, string) (DailyResult, string, error)
	Set(context.Context, DailyResult, string) error
	Invalidate(context.Context, string) error
}
