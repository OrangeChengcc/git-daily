package listdaily

import (
	"context"
	"log/slog"
	"time"

	"golang.org/x/sync/singleflight"
)

var PublicationLocation = time.FixedZone("Asia/Shanghai", 8*60*60)

type Handler struct {
	store     Store
	cache     Cache
	startDate string
	count     int
	now       func() time.Time
	reads     singleflight.Group
}

func New(store Store, cache Cache, startDate string, count int) *Handler {
	return &Handler{store: store, cache: cache, startDate: startDate, count: count, now: time.Now}
}

// WithClock sets the clock before the service is shared with handlers or jobs.
func (h *Handler) WithClock(now func() time.Time) *Handler {
	h.now = now
	return h
}

func (h *Handler) validDate(date string) bool {
	parsed, err := time.Parse("2006-01-02", date)
	return err == nil && parsed.Format("2006-01-02") == date && date >= h.startDate && date <= h.now().In(PublicationLocation).Format("2006-01-02")
}

func (h *Handler) List(ctx context.Context, date string) (DailyResult, error) {
	if date == "" {
		date = h.now().In(PublicationLocation).Format("2006-01-02")
	}
	if !h.validDate(date) {
		return DailyResult{}, ErrInvalidDailyDate
	}
	// A cancelled HTTP client must not cancel another client's shared read.
	ch := h.reads.DoChan(date, func() (any, error) {
		readCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 4*time.Second)
		defer cancel()
		return h.readThrough(readCtx, date)
	})
	select {
	case <-ctx.Done():
		return DailyResult{}, ctx.Err()
	case value := <-ch:
		if value.Err != nil {
			return DailyResult{}, value.Err
		}
		result := value.Val.(DailyResult)
		result.Today = h.now().In(PublicationLocation).Format("2006-01-02")
		result.StartDate = h.startDate
		return result, nil
	}
}

func (h *Handler) readThrough(ctx context.Context, date string) (DailyResult, error) {
	revision := ""
	if h.cache != nil {
		cached, version, err := h.cache.Get(ctx, date)
		revision = version
		if err == nil {
			ids := make([]string, len(cached.Projects))
			for i, p := range cached.Projects {
				ids[i] = p.ID
			}
			public, err := h.store.PublicProjectIDs(ctx, ids)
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
	result, err := h.store.ReadDaily(ctx, date)
	if err != nil {
		return DailyResult{}, err
	}
	if h.cache != nil {
		if err := h.cache.Set(ctx, result, revision); err != nil {
			slog.Warn("daily recommendation cache write failed", "date", date)
		}
	}
	return result, nil
}

func (h *Handler) PublicationDate() string {
	return h.now().In(PublicationLocation).Format("2006-01-02")
}

func (h *Handler) ValidDate(date string) bool {
	return h.validDate(date)
}

func (h *Handler) Count() int {
	return h.count
}

func (h *Handler) Refresh(ctx context.Context, date string) error {
	if h.cache != nil {
		if err := h.cache.Invalidate(ctx, date); err != nil {
			slog.Warn("daily publication cache invalidation failed", "date", date)
		} else {
			// Bypass any read started before publication when warming the new version.
			h.reads.Forget(date)
			_, err := h.readThrough(ctx, date)
			return err
		}
	}
	return nil
}
