// Package listprojects returns the public project catalog.
package listprojects

import (
	"context"
	"log/slog"
	"time"

	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"

	"golang.org/x/sync/singleflight"
)

type Store interface {
	ListProjects(context.Context) ([]catalogapi.ProjectRecord, error)
	PublicProjectIDs(context.Context, []string) ([]string, error)
}

type Cache interface {
	Get(context.Context) (Result, string, error)
	Set(context.Context, Result, string) error
}

type Result struct {
	Projects    []catalogapi.Project
	Unavailable bool
}

type Handler struct {
	store Store
	cache Cache
	reads singleflight.Group
}

func New(store Store, cache Cache) *Handler {
	return &Handler{store: store, cache: cache}
}

func (h *Handler) Execute(ctx context.Context) (Result, error) {
	call := h.reads.DoChan("all", func() (any, error) {
		// A cancelled client must not cancel another client sharing the read.
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		return h.readThrough(readCtx)
	})
	select {
	case <-ctx.Done():
		return Result{}, ctx.Err()
	case result := <-call:
		if result.Err != nil {
			return Result{}, result.Err
		}
		return result.Val.(Result), nil
	}
}

func (h *Handler) readThrough(ctx context.Context) (Result, error) {
	revision := ""
	if h.cache != nil {
		result, version, err := h.cache.Get(ctx)
		revision = version
		if err == nil {
			ids := make([]string, len(result.Projects))
			for i, p := range result.Projects {
				ids[i] = p.ID
			}
			public, err := h.store.PublicProjectIDs(ctx, ids)
			if err != nil {
				return Result{}, err
			}
			allowed := make(map[string]bool, len(public))
			for _, id := range public {
				allowed[id] = true
			}
			filtered := make([]catalogapi.Project, 0, len(result.Projects))
			for _, p := range result.Projects {
				if allowed[p.ID] {
					filtered = append(filtered, p)
				}
			}
			result.Projects = filtered
			return result, nil
		}
	}
	rows, err := h.store.ListProjects(ctx)
	if err != nil {
		return Result{}, err
	}
	result := Result{Projects: make([]catalogapi.Project, 0, len(rows))}
	for _, row := range rows {
		p := row.Project
		result.Projects = append(result.Projects, p)
		result.Unavailable = result.Unavailable || !p.DataAvailable || row.SyncFailed
	}
	if h.cache != nil {
		if err := h.cache.Set(ctx, result, revision); err != nil {
			slog.Warn("project cache write failed")
		}
	}
	return result, nil
}
