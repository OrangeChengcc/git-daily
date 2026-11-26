package postgres

import (
	"context"

	"gitdaily/api/internal/contracts/github"

	application "gitdaily/api/internal/contexts/discovery/top100/application"

	catalogapi "gitdaily/api/internal/contexts/catalog/api"
	"gitdaily/api/internal/platform/postgres"

	"gorm.io/gorm"
)

// ProjectCatalog is the subset of Catalog operations this adapter needs.
type ProjectCatalog interface {
	ExistingProjectsByGitHubIDs(context.Context, []int64) (map[int64]string, error)
	ProjectRecordsByIDs(context.Context, []string) ([]catalogapi.ProjectRecord, error)
	ImportRepository(context.Context, github.Repository) (bool, error)
	TrySyncLock(context.Context) (func(), bool, error)
}

// Repository owns Top100 persistence coordination while delegating project
// metadata to the shared projects Catalog.
type Repository struct {
	database *gorm.DB
	catalog  ProjectCatalog
}

func NewRepository(database *gorm.DB, catalog ProjectCatalog) *Repository {
	return &Repository{database: database, catalog: catalog}
}

func (r *Repository) ExistingTop100Projects(ctx context.Context, ids []int64) (map[int64]string, error) {
	return r.catalog.ExistingProjectsByGitHubIDs(ctx, ids)
}

func (r *Repository) ProjectRecordsByIDs(ctx context.Context, ids []string) ([]catalogapi.ProjectRecord, error) {
	return r.catalog.ProjectRecordsByIDs(ctx, ids)
}

func (r *Repository) ImportRepository(ctx context.Context, repo github.Repository) (bool, error) {
	return r.catalog.ImportRepository(ctx, repo)
}

func (r *Repository) TryTop100SyncLock(ctx context.Context) (func(), bool, error) {
	return postgres.TrySessionLock(ctx, r.database, 714203504)
}

func (r *Repository) TrySyncLock(ctx context.Context) (func(), bool, error) {
	return r.catalog.TrySyncLock(ctx)
}

var _ application.Store = (*Repository)(nil)
