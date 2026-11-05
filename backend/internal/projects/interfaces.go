package projects

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
)

type Store interface {
	ListProjects(context.Context) ([]ProjectRecord, error)
	ListTags(context.Context) ([]string, error)
	ListSyncCandidates(context.Context, time.Time, int32) ([]SyncCandidate, error)
	SaveChecked(context.Context, string, github.Repository, time.Time, time.Time) (bool, error)
	RecordSyncFailure(context.Context, string, time.Time, time.Time) (bool, error)
	SyncPausedUntil(context.Context) (time.Time, error)
	PauseSync(context.Context, time.Time) error
	TrySyncLock(context.Context) (func(), bool, error)
}

type GitHubClient interface {
	GetRepository(context.Context, string) (github.Repository, error)
	GetRepositoryByID(context.Context, int64) (github.Repository, error)
}

type ProjectCache interface {
	Get(context.Context) (ListResponse, string, error)
	Set(context.Context, ListResponse, string) error
	Invalidate(context.Context) error
}
