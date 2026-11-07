package top100

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/projects"
)

type Store interface {
	ExistingTop100Projects(context.Context, []int64) (map[int64]string, error)
	ProjectRecordsByIDs(context.Context, []string) ([]projects.ProjectRecord, error)
	ImportRepository(context.Context, github.Repository) (bool, error)
	TryTop100SyncLock(context.Context) (func(), bool, error)
	TrySyncLock(context.Context) (func(), bool, error)
	SyncPausedUntil(context.Context) (time.Time, error)
	PauseSync(context.Context, time.Time) error
}

type Client interface {
	SearchRepositories(context.Context, string, int) (github.SearchResult, error)
	GetRepository(context.Context, string) (github.Repository, error)
}

// BoardStore holds only ordered project IDs and the ranking acquisition time.
type BoardStore interface {
	Load(context.Context) (Board, error)
	Save(context.Context, Board) error
}
