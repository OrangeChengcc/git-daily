package daily

import (
	"context"

	"gitdaily/api/internal/projects"
)

type Store interface {
	ReadDaily(context.Context, string) (projects.DailyResult, error)
	PublishDaily(context.Context, string, func([]projects.DailyCandidate) []string) (projects.DailyGenerationResult, error)
}

type Cache interface {
	Get(context.Context, string) (projects.DailyResult, string, error)
	Set(context.Context, projects.DailyResult, string) error
	Invalidate(context.Context, string) error
}
