package application

import (
	"context"
	"log/slog"
	"time"

	"golang.org/x/sync/singleflight"
)

var PublicationLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

type DailyService struct {
	store     Store
	cache     Cache
	startDate string
	count     int
	now       func() time.Time
	reads     singleflight.Group
}

func NewDailyService(store Store, cache Cache, startDate string, count int) *DailyService {
	return &DailyService{store: store, cache: cache, startDate: startDate, count: count, now: time.Now}
}

// WithClock sets the clock before the service is shared with handlers or jobs.
func (s *DailyService) WithClock(now func() time.Time) *DailyService {
	s.now = now
	return s
}

func (s *DailyService) validDate(date string) bool {
	parsed, err := time.Parse("2006-01-02", date)
	return err == nil && parsed.Format("2006-01-02") == date && date >= s.startDate && date <= s.now().In(PublicationLocation).Format("2006-01-02")
}

func (s *DailyService) List(ctx context.Context, date string) (DailyResult, error) {
	if date == "" {
		date = s.now().In(PublicationLocation).Format("2006-01-02")
	}
	if !s.validDate(date) {
		return DailyResult{}, ErrInvalidDailyDate
	}
	// A cancelled HTTP client must not cancel another client's shared read.
	ch := s.reads.DoChan(date, func() (any, error) {
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		return s.readThrough(readCtx, date)
	})
	select {
	case <-ctx.Done():
		return DailyResult{}, ctx.Err()
	case value := <-ch:
		if value.Err != nil {
			return DailyResult{}, value.Err
		}
		result := value.Val.(DailyResult)
		result.Today = s.now().In(PublicationLocation).Format("2006-01-02")
		result.StartDate = s.startDate
		return result, nil
	}
}

func (s *DailyService) readThrough(ctx context.Context, date string) (DailyResult, error) {
	revision := ""
	if s.cache != nil {
		cached, version, err := s.cache.Get(ctx, date)
		revision = version
		if err == nil {
			ids := make([]string, len(cached.Projects))
			for i, p := range cached.Projects {
				ids[i] = p.ID
			}
			public, err := s.store.PublicProjectIDs(ctx, ids)
			if err != nil {
				return DailyResult{}, err
			}
			allowed := make(map[string]bool, len(public))
			for _, id := range public {
				allowed[id] = true
			}
			filtered := make([]Project, 0, len(cached.Projects))
			for _, p := range cached.Projects {
				if allowed[p.ID] {
					filtered = append(filtered, p)
				}
			}
			cached.Unavailable = cached.Unavailable || len(filtered) != len(cached.Projects)
			cached.Projects = filtered
			return cached, nil
		}
	}
	result, err := s.store.ReadDaily(ctx, date)
	if err != nil {
		return DailyResult{}, err
	}
	if s.cache != nil {
		if err := s.cache.Set(ctx, result, revision); err != nil {
			slog.Warn("daily recommendation cache write failed", "date", date)
		}
	}
	return result, nil
}
