package trending

import (
	"context"
	"time"

	"gitdaily/api/internal/github"
	"gitdaily/api/internal/platform/postgres"
	"gitdaily/api/internal/projects"
	"gorm.io/gorm"
)

// Repository owns Trending synchronization locks and delegates project
// catalog operations to the shared projects Catalog.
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

func (r *Repository) TryTrendingSyncLock(ctx context.Context) (func(), bool, error) {
	return postgres.TrySessionLock(ctx, r.database, 714203503)
}

func (r *Repository) SyncPausedUntil(ctx context.Context) (time.Time, error) {
	return r.catalog.SyncPausedUntil(ctx)
}

func (r *Repository) TrySyncLock(ctx context.Context) (func(), bool, error) {
	return r.catalog.TrySyncLock(ctx)
}

func (r *Repository) ReusableProject(ctx context.Context, path string) (projects.Project, error) {
	return r.catalog.ReusableProject(ctx, path)
}

func (r *Repository) ImportRepositoryIfChanged(ctx context.Context, repo github.Repository) (bool, error) {
	return r.catalog.ImportRepositoryIfChanged(ctx, repo)
}

func (r *Repository) TrendingProject(ctx context.Context, id int64) (projects.Project, error) {
	return r.catalog.GetProjectByGitHubID(ctx, id)
}

func (r *Repository) PauseSync(ctx context.Context, until time.Time) error {
	return r.catalog.PauseSync(ctx, until)
}

var _ OfficialStore = (*Repository)(nil)
