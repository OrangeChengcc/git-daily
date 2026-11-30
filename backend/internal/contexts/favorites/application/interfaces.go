package application

import (
	"context"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
	"gitdaily/api/internal/contracts/github"
)

type Store interface {
	List(context.Context, string) ([]string, error)
	Add(context.Context, string, string) error
	Remove(context.Context, string, string) error
}

type ProjectReader interface {
	ProjectsByIDs(context.Context, []string) ([]catalogapi.Project, error)
}

type SyncStore interface {
	Add(context.Context, string, string) error
	Remove(context.Context, string, string) error
	GitHubPath(context.Context, string) (string, error)
	AddSynced(context.Context, string, string, time.Time) error
	RemoveMissing(context.Context, string, time.Time) error
	FindProject(context.Context, int64, string) (string, error)
	InsertProject(context.Context, github.Repository) error
}

// BatchSyncStore is an optional fast path for full Star reconciliation. The
// legacy SyncStore methods remain available for small or external stores.
type BatchSyncStore interface {
	SyncStore
	FindProjects(context.Context, []github.StarredRepository) ([]ResolvedProject, error)
	AddSyncedBatch(context.Context, string, []SyncedFavorite) error
}

type StarOperations interface {
	Add(context.Context, string, string) error
	Remove(context.Context, string, string) error
	List(context.Context, string) ([]github.StarredRepository, error)
	UserIDs(context.Context) ([]string, error)
}

type ProjectWriter interface {
	Save(context.Context, string, github.Repository) error
}

type ProjectInvalidator interface{ Invalidate(context.Context) error }
