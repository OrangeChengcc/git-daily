package postgres

import (
	"context"

	"gitdaily/api/internal/contracts/github"

	application "gitdaily/api/internal/contexts/discovery/trending/application"

	catalogapi "gitdaily/api/internal/contexts/catalog/api"
	"gitdaily/api/internal/platform/postgres"

	"gorm.io/gorm"
)

// ProjectCatalog is the subset of Catalog operations this adapter needs.
type ProjectCatalog interface {
	ReusableProject(context.Context, string) (catalogapi.Project, error)
	ImportRepositoryIfChanged(context.Context, github.Repository) (bool, error)
	GetProjectByGitHubID(context.Context, int64) (catalogapi.Project, error)
	ProjectsByIDs(context.Context, []string) ([]catalogapi.Project, error)
	TrySyncLock(context.Context) (func(), bool, error)
}

// Repository owns Trending synchronization locks and delegates project
// catalog operations to the shared projects Catalog.
type Repository struct {
	database *gorm.DB
	catalog  ProjectCatalog
}

func NewRepository(database *gorm.DB, catalog ProjectCatalog) *Repository {
	return &Repository{database: database, catalog: catalog}
}

func (r *Repository) TryTrendingSyncLock(ctx context.Context) (func(), bool, error) {
	return postgres.TrySessionLock(ctx, r.database, 714203503)
}

func (r *Repository) TrySyncLock(ctx context.Context) (func(), bool, error) {
	return r.catalog.TrySyncLock(ctx)
}

func (r *Repository) ReusableProject(ctx context.Context, path string) (catalogapi.Project, error) {
	return r.catalog.ReusableProject(ctx, path)
}

func (r *Repository) ImportRepositoryIfChanged(ctx context.Context, repo github.Repository) (bool, error) {
	return r.catalog.ImportRepositoryIfChanged(ctx, repo)
}

func (r *Repository) TrendingProject(ctx context.Context, id int64) (catalogapi.Project, error) {
	return r.catalog.GetProjectByGitHubID(ctx, id)
}

func (r *Repository) ProjectsByIDs(ctx context.Context, ids []string) ([]catalogapi.Project, error) {
	return r.catalog.ProjectsByIDs(ctx, ids)
}

var _ application.OfficialStore = (*Repository)(nil)
