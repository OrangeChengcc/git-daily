package listtrending

import (
	"context"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

type Handler struct {
	repository Store
	cache      Cache
	interval   time.Duration
	mutex      sync.RWMutex
	boards     map[string]TrendingResult
	failed     map[string]bool
	reads      singleflight.Group
}

func ValidPeriod(period string) bool {
	return period == "daily" || period == "weekly" || period == "monthly"
}

func New(repository Store, cache Cache, interval time.Duration) *Handler {
	return &Handler{repository: repository, cache: cache, interval: interval, boards: map[string]TrendingResult{}, failed: map[string]bool{}}
}

func (h *Handler) List(ctx context.Context, period string) (TrendingResult, error) {
	if !ValidPeriod(period) {
		return TrendingResult{}, fmt.Errorf("invalid trending period")
	}
	call := h.reads.DoChan(period, func() (any, error) {
		// A cancelled client must not cancel another client sharing the hydrate.
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		return h.listOnce(readCtx, period)
	})
	select {
	case <-ctx.Done():
		return TrendingResult{}, ctx.Err()
	case result := <-call:
		if result.Err != nil {
			return TrendingResult{}, result.Err
		}
		return result.Val.(TrendingResult), nil
	}
}

func (h *Handler) listOnce(ctx context.Context, period string) (TrendingResult, error) {
	h.mutex.RLock()
	result, found := h.boards[period]
	failed := h.failed[period]
	h.mutex.RUnlock()
	if !found && h.cache != nil {
		var err error
		result, err = h.cache.Load(ctx, period)
		if err == nil && result.Period == period && len(result.Projects) > 0 && len(result.Projects) <= 15 && result.UpdatedAt != nil {
			found = true
			h.mutex.Lock()
			if _, exists := h.boards[period]; !exists {
				h.boards[period] = result
			}
			h.mutex.Unlock()
		}
	}
	if !found {
		return TrendingResult{Projects: []TrendingProject{}, Period: period, Page: 1, PageSize: 15, Unavailable: true}, nil
	}
	result.Unavailable = result.Unavailable || failed || time.Since(*result.UpdatedAt) > 2*h.interval
	ids := make([]string, len(result.Projects))
	for i, item := range result.Projects {
		ids[i] = item.ID
	}
	current, err := h.repository.ProjectsByIDs(ctx, ids)
	if err != nil {
		// Cached metadata cannot establish whether public access was withdrawn.
		return TrendingResult{}, err
	}
	byID := make(map[string]Project, len(current))
	for _, project := range current {
		byID[project.ID] = project
	}
	// The cached board's slice is shared with concurrent readers and Sync.
	// Copy before hydrating so updated content never mutates the snapshot.
	items := make([]TrendingProject, 0, len(result.Projects))
	for _, item := range result.Projects {
		if project, exists := byID[item.ID]; exists {
			item.Project = project
			items = append(items, item)
		} else {
			result.Unavailable = true
		}
	}
	result.Projects = items
	return result, nil
}

func (h *Handler) Publish(period string, result TrendingResult) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	h.boards[period] = result
	h.failed[period] = false
}

func (h *Handler) MarkFailed(period string) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	h.failed[period] = true
}

func (h *Handler) snapshot(period string) (TrendingResult, error) {
	h.mutex.RLock()
	defer h.mutex.RUnlock()
	result, exists := h.boards[period]
	if !exists {
		return TrendingResult{}, ErrNotFound
	}
	return result, nil
}

func (h *Handler) Forget(period string) {
	h.mutex.Lock()
	defer h.mutex.Unlock()
	delete(h.boards, period)
}
