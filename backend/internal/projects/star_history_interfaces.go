package projects

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
)

type TrendingStore interface {
	ListStarSyncCandidates(context.Context, time.Time) ([]StarSyncCandidate, error)
	SaveStarHistory(context.Context, string, []github.StarWeek, StarTotals, time.Time) error
	MarkStarSyncFailed(context.Context, string) error
	TryStarSyncLock(context.Context) (func(), bool, error)
}

type StarHistoryClient interface {
	GetStarHistory(context.Context, string) ([]github.StarWeek, error)
}
