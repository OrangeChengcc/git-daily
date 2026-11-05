package projects

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
)

type OfficialTrendingClient interface {
	GetTrending(context.Context, string) ([]github.TrendingEntry, error)
}

type OfficialTrendingStore interface {
	TryTrendingSyncLock(context.Context) (func(), bool, error)
	SyncPausedUntil(context.Context) (time.Time, error)
	TrySyncLock(context.Context) (func(), bool, error)
	ReusableProject(context.Context, string) (Project, error)
	ImportRepositoryIfChanged(context.Context, github.Repository) (bool, error)
	TrendingProject(context.Context, int64) (Project, error)
	PauseSync(context.Context, time.Time) error
}

type TrendingCache interface {
	Load(context.Context, string) (TrendingResponse, error)
	Save(context.Context, string, TrendingResponse) error
}
