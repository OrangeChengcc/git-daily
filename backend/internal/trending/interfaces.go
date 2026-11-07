package trending

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/projects"
)

type OfficialClient interface {
	GetTrending(context.Context, string) ([]github.TrendingEntry, error)
}
type OfficialStore interface {
	TryTrendingSyncLock(context.Context) (func(), bool, error)
	SyncPausedUntil(context.Context) (time.Time, error)
	TrySyncLock(context.Context) (func(), bool, error)
	ReusableProject(context.Context, string) (projects.Project, error)
	ImportRepositoryIfChanged(context.Context, github.Repository) (bool, error)
	TrendingProject(context.Context, int64) (projects.Project, error)
	PauseSync(context.Context, time.Time) error
}
type Cache interface {
	Load(context.Context, string) (TrendingResult, error)
	Save(context.Context, string, TrendingResult) error
	Invalidate(context.Context) error
}
