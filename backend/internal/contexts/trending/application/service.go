package application

import (
	"context"
	"fmt"
	"gitdaily/api/internal/contracts/github"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

type OfficialTrendingService struct {
	pause        github.SyncPause
	repository   OfficialTrendingStore
	github       GitHubClient
	source       OfficialTrendingClient
	cache        TrendingCache
	projectCache ProjectCache
	interval     time.Duration
	mutex        sync.RWMutex
	boards       map[string]TrendingResult
	failed       map[string]bool
	reads        singleflight.Group
}

func ValidPeriod(period string) bool {
	return period == "daily" || period == "weekly" || period == "monthly"
}

func NewOfficialTrendingService(repository OfficialTrendingStore, client GitHubClient, source OfficialTrendingClient, cache TrendingCache, projectCache ProjectCache, interval time.Duration) *OfficialTrendingService {
	return &OfficialTrendingService{pause: &github.Pause{}, repository: repository, github: client, source: source, cache: cache, projectCache: projectCache, interval: interval, boards: map[string]TrendingResult{}, failed: map[string]bool{}}
}

func (s *OfficialTrendingService) List(ctx context.Context, period string) (TrendingResult, error) {
	if !ValidPeriod(period) {
		return TrendingResult{}, fmt.Errorf("invalid trending period")
	}
	call := s.reads.DoChan(period, func() (any, error) {
		// A cancelled client must not cancel another client sharing the hydrate.
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		return s.listOnce(readCtx, period)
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

func (s *OfficialTrendingService) listOnce(ctx context.Context, period string) (TrendingResult, error) {
	s.mutex.RLock()
	result, found := s.boards[period]
	failed := s.failed[period]
	s.mutex.RUnlock()
	if !found && s.cache != nil {
		var err error
		result, err = s.cache.Load(ctx, period)
		if err == nil && result.Period == period && len(result.Projects) > 0 && len(result.Projects) <= 15 && result.UpdatedAt != nil {
			found = true
			s.mutex.Lock()
			if _, exists := s.boards[period]; !exists {
				s.boards[period] = result
			}
			s.mutex.Unlock()
		}
	}
	if !found {
		return TrendingResult{Projects: []TrendingProject{}, Period: period, Page: 1, PageSize: 15, Unavailable: true}, nil
	}
	result.Unavailable = result.Unavailable || failed || time.Since(*result.UpdatedAt) > 2*s.interval
	ids := make([]string, len(result.Projects))
	for i, item := range result.Projects {
		ids[i] = item.ID
	}
	current, err := s.repository.ProjectsByIDs(ctx, ids)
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

// UsePause configures the shared pause before starting background workers.
func (s *OfficialTrendingService) UsePause(pause github.SyncPause) {
	if pause != nil {
		s.pause = pause
	}
}
