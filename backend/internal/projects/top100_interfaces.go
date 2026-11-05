package projects

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
)

type Top100Store interface {
	LatestTop100Snapshot(context.Context) (Top100Snapshot, error)
	ExistingTop100GitHubIDs(context.Context, []int64) (map[int64]bool, error)
	ListTop100Entries(context.Context, int64, int) ([]Top100Project, bool, error)
	PublishTop100(context.Context, []int64, time.Time) error
	ImportRepository(context.Context, github.Repository) (bool, error)
	TryTop100SyncLock(context.Context) (func(), bool, error)
	TrySyncLock(context.Context) (func(), bool, error)
	SyncPausedUntil(context.Context) (time.Time, error)
	PauseSync(context.Context, time.Time) error
}

type Top100Client interface {
	SearchRepositories(context.Context, string, int) (github.SearchResult, error)
	GetRepository(context.Context, string) (github.Repository, error)
}
