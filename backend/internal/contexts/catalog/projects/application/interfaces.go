package application

import (
	"context"
	"gitdaily/api/internal/contracts/github"
	projecttasksapp "gitdaily/api/internal/process/projecttasks/application"
	"time"
)

type Store interface {
	ListProjects(context.Context) ([]ProjectRecord, error)
	PublicProjectIDs(context.Context, []string) ([]string, error)
	ListSyncCandidates(context.Context, time.Time, int32) ([]SyncCandidate, error)
	SaveClaimed(context.Context, SyncCandidate, github.Repository, time.Time, time.Time) (bool, error)
	FailClaimed(context.Context, SyncCandidate, time.Time, time.Time, string) (bool, error)
	Release(context.Context, []projecttasksapp.Claim) error
	TrySyncLock(context.Context) (func(), bool, error)
}

type GitHubClient interface {
	GetRepository(context.Context, string) (github.Repository, error)
	GetRepositoryByID(context.Context, int64) (github.Repository, error)
}

type ProjectCache interface {
	Get(context.Context) (ListResult, string, error)
	Set(context.Context, ListResult, string) error
	Invalidate(context.Context) error
}
