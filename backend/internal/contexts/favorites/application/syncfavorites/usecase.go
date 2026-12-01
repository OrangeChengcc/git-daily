package syncfavorites

import (
	"context"
	"errors"
	"log/slog"
	"time"

	identityapi "gitdaily/api/internal/contexts/auth/contracts"
	"gitdaily/api/internal/contexts/favorites/application/favoriteerr"
	"gitdaily/api/internal/contexts/favorites/application/userlock"
	favoritesapi "gitdaily/api/internal/contexts/favorites/contracts"
	"gitdaily/api/internal/shared/github"
)

type Store interface {
	GitHubPath(context.Context, string) (string, error)
	AddSynced(context.Context, string, string, time.Time) error
	RemoveMissing(context.Context, string, time.Time) error
	FindProject(context.Context, int64, string) (string, error)
	InsertProject(context.Context, github.Repository) error
}

// BatchSyncStore is an optional fast path for full Star reconciliation. The
// legacy Store methods remain available for small or external stores.
type BatchSyncStore interface {
	Store
	FindProjects(context.Context, []favoritesapi.StarredRepository) ([]ResolvedProject, error)
	AddSyncedBatch(context.Context, string, []SyncedFavorite) error
}

type Stars interface {
	List(context.Context, string) ([]favoritesapi.StarredRepository, error)
	UserIDs(context.Context) ([]string, error)
}

type ProjectWriter interface {
	Save(context.Context, string, github.Repository) error
}

type ProjectInvalidator interface{ Invalidate(context.Context) error }

// ResolvedProject links a GitHub Star payload to the stable local project ID.
type ResolvedProject struct {
	GitHubID       int64
	RepositoryPath string
	ProjectID      string
}

// SyncedFavorite is the compact relation update written during a full sync.
type SyncedFavorite struct {
	ProjectID string
	StarredAt time.Time
}

type UseCase struct {
	store        Store
	stars        Stars
	projectRepo  ProjectWriter
	projectCache ProjectInvalidator
	locker       *userlock.Locker
}

func New(store Store, stars Stars, projectRepo ProjectWriter, projectCache ProjectInvalidator, locker *userlock.Locker) *UseCase {
	return &UseCase{store: store, stars: stars, projectRepo: projectRepo, projectCache: projectCache, locker: locker}
}

func (u *UseCase) SyncUser(ctx context.Context, userID string) error {
	if u.stars == nil {
		return favoriteerr.ErrGitHubNotConnected
	}
	unlock, err := u.locker.Lock(ctx, userID)
	if err != nil {
		return err
	}
	defer unlock()
	started := time.Now().UTC()
	items, err := u.stars.List(ctx, userID)
	if err != nil {
		if errors.Is(err, identityapi.ErrNotConnected) {
			return favoriteerr.ErrGitHubNotConnected
		}
		return err
	}
	publicItems := make([]favoritesapi.StarredRepository, 0, len(items))
	for _, item := range items {
		if item.Repository.Visibility == "public" {
			publicItems = append(publicItems, item)
		} else if u.projectRepo != nil && (item.Repository.Visibility == "private" || item.Repository.Visibility == "internal") {
			id, err := u.store.FindProject(ctx, item.Repository.ID, item.Repository.FullName)
			if err == nil {
				if err := u.projectRepo.Save(ctx, id, item.Repository); err != nil {
					return err
				}
			} else if !errors.Is(err, favoriteerr.ErrProjectNotFound) {
				return err
			}
		}
	}
	items = publicItems
	if batchStore, ok := u.store.(BatchSyncStore); ok && u.projectRepo != nil {
		return u.syncUserBatch(ctx, userID, items, started, batchStore)
	}
	for _, item := range items {
		projectID, err := u.EnsureProject(ctx, item.Repository)
		if err != nil {
			return err
		}
		if err := u.store.AddSynced(ctx, userID, projectID, item.StarredAt); err != nil {
			return err
		}
	}
	return u.store.RemoveMissing(ctx, userID, started)
}

// SyncAll reconciles favorites for each user with a connected GitHub account.
func (u *UseCase) SyncAll(ctx context.Context) {
	if u.stars == nil {
		return
	}
	ids, err := u.stars.UserIDs(ctx)
	if err != nil {
		slog.Warn("GitHub favorites sync could not list users", "error", err)
		return
	}
	for _, userID := range ids {
		if err := u.SyncUser(ctx, userID); err != nil && ctx.Err() == nil {
			slog.Warn("GitHub favorites sync failed", "user_id", userID, "error", err)
		}
	}
}
