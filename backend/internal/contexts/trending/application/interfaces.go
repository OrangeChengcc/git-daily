package application

import (
	"context"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"
	"gitdaily/api/internal/contracts/github"
)

type OfficialClient interface {
	GetTrending(context.Context, string) ([]github.TrendingEntry, error)
}
type GitHubClient interface {
	GetRepository(context.Context, string) (github.Repository, error)
}
type ProjectCache interface{ Invalidate(context.Context) error }

type OfficialStore interface {
	ProjectsByIDs(context.Context, []string) ([]catalogapi.Project, error)
	TryTrendingSyncLock(context.Context) (func(), bool, error)
	TrySyncLock(context.Context) (func(), bool, error)
	ReusableProject(context.Context, string) (catalogapi.Project, error)
	ImportRepositoryIfChanged(context.Context, github.Repository) (bool, error)
	TrendingProject(context.Context, int64) (catalogapi.Project, error)
}
type Cache interface {
	Load(context.Context, string) (TrendingResult, error)
	Save(context.Context, string, TrendingResult) error
	Invalidate(context.Context) error
}
