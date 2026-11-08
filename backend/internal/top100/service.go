package top100

import (
	"context"
	"errors"
	"fmt"
	"gitdaily/api/internal/github"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	top100Limit    = 100
	top100PageSize = 20
	top100Interval = 7 * 24 * time.Hour
	top100Query    = "stars:>0 is:public fork:true"
)

type Top100Service struct {
	pause           github.SyncPause
	store           Store
	boards          BoardStore
	github          Client
	cache           ProjectCache
	now             func() time.Time
	requestInterval time.Duration
	reads           singleflight.Group
}

func NewTop100Service(store Store, client Client, boards BoardStore, cache ProjectCache) *Top100Service {
	return &Top100Service{pause: &github.Pause{}, store: store, github: client, boards: boards, cache: cache, now: time.Now, requestInterval: 300 * time.Millisecond}
}

// Reads never access GitHub or recalculate ranks from the project pool.
func (s *Top100Service) List(ctx context.Context, page int) (Top100Result, error) {
	if page < 1 || page > top100Limit/top100PageSize {
		return Top100Result{}, fmt.Errorf("invalid Top100 page")
	}
	call := s.reads.DoChan(fmt.Sprintf("page:%d", page), func() (any, error) {
		// A cancelled client must not cancel another client sharing the hydrate.
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		return s.listOnce(readCtx, page)
	})
	select {
	case <-ctx.Done():
		return Top100Result{}, ctx.Err()
	case result := <-call:
		if result.Err != nil {
			return Top100Result{}, result.Err
		}
		return result.Val.(Top100Result), nil
	}
}

func (s *Top100Service) listOnce(ctx context.Context, page int) (Top100Result, error) {
	result := Top100Result{Projects: []Top100Project{}, Page: page, PageSize: top100PageSize}
	board, err := s.boards.Load(ctx)
	if errors.Is(err, ErrNotFound) {
		result.Page = 1
		result.Unavailable = true
		return result, nil
	}
	if err != nil {
		return result, err
	}
	result.Total = len(board.ProjectIDs)
	result.UpdatedAt = &board.FetchedAt
	result.Unavailable = s.now().Sub(board.FetchedAt) >= top100Interval
	start := (page - 1) * top100PageSize
	ids := board.ProjectIDs[start : start+top100PageSize]
	records, err := s.store.ProjectRecordsByIDs(ctx, ids)
	if err != nil {
		return result, err
	}
	byID := make(map[string]Project, len(records))
	for _, record := range records {
		byID[record.Project.ID] = record.Project
		result.Unavailable = result.Unavailable || record.SyncFailed || !record.Project.DataAvailable
	}
	for index, id := range ids {
		project, exists := byID[id]
		if !exists {
			// Redis has no foreign key: retain the rank if a project was removed.
			project = Project{ID: id}
			result.Unavailable = true
		}
		result.Projects = append(result.Projects, Top100Project{Project: project, Rank: start + index + 1})
	}
	return result, nil
}

// UsePause configures the shared pause before starting background workers.
func (s *Top100Service) UsePause(pause github.SyncPause) {
	if pause != nil {
		s.pause = pause
	}
}
