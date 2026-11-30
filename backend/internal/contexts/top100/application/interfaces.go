package application

import (
	"context"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
	"gitdaily/api/internal/contracts/github"
)

type ProjectCache interface{ Invalidate(context.Context) error }

type Store interface {
	ExistingTop100Projects(context.Context, []int64) (map[int64]string, error)
	ProjectRecordsByIDs(context.Context, []string) ([]catalogapi.ProjectRecord, error)
	ImportRepository(context.Context, github.Repository) (bool, error)
	TryTop100SyncLock(context.Context) (func(), bool, error)
	TrySyncLock(context.Context) (func(), bool, error)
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
