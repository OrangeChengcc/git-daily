package top100

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/platform/postgres"
	"gitdaily/api/internal/projects"
	"gorm.io/gorm"
)

// Repository owns Top100 persistence coordination while delegating project
// metadata to the shared projects Catalog.
type Repository struct {
	database *gorm.DB
	catalog  *projects.Repository
}

func NewRepository(database *gorm.DB, catalog *projects.Repository) *Repository {
	if catalog == nil {
		catalog = projects.NewRepository(database)
	}
	return &Repository{database: database, catalog: catalog}
}

func (r *Repository) ExistingTop100Projects(ctx context.Context, ids []int64) (map[int64]string, error) {
	return r.catalog.ExistingProjectsByGitHubIDs(ctx, ids)
}

func (r *Repository) ProjectRecordsByIDs(ctx context.Context, ids []string) ([]projects.ProjectRecord, error) {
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

func (r *Repository) SyncPausedUntil(ctx context.Context) (time.Time, error) {
	return r.catalog.SyncPausedUntil(ctx)
}

func (r *Repository) PauseSync(ctx context.Context, until time.Time) error {
	return r.catalog.PauseSync(ctx, until)
}

var _ Store = (*Repository)(nil)
