package projects

import (
	"context"
	"fmt"
	"math"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
)

const starDaySeconds int64 = 24 * 60 * 60

type TrendingProject struct {
	Project
	Growth       int64     `json:"growth"`
	CalculatedAt time.Time `json:"calculatedAt"`
}

type TrendingResponse struct {
	Projects    []TrendingProject `json:"projects"`
	Period      string            `json:"period"`
	Page        int               `json:"page"`
	PageSize    int               `json:"pageSize"`
	Total       int               `json:"total"`
	Unavailable bool              `json:"unavailable"`
	UpdatedAt   *time.Time        `json:"updatedAt"`
}

type StarTotals struct {
	Today, Days7, Days30 *int64
}

type TrendingStore interface {
	ListStarSyncCandidates(context.Context, time.Time) ([]db.ProjectCatalog, error)
	SaveStarHistory(context.Context, string, []github.StarWeek, StarTotals, time.Time) error
	MarkStarSyncFailed(context.Context, string) error
	TryStarSyncLock(context.Context) (func(), bool, error)
}

type StarHistoryClient interface {
	GetStarHistory(context.Context, string) ([]github.StarWeek, error)
}

type TrendingService struct {
	store    TrendingStore
	github   StarHistoryClient
	interval time.Duration
	now      func() time.Time
}

func NewTrendingService(store TrendingStore, client StarHistoryClient, interval time.Duration) *TrendingService {
	return &TrendingService{store: store, github: client, interval: interval, now: time.Now}
}

// Anchor day buckets to the provider's week timestamp, never to local midnight.
func starDay(at time.Time, week int64) (int64, bool) {
	elapsed := at.Unix() - week
	if elapsed < 0 || elapsed >= 7*starDaySeconds {
		return 0, false
	}
	return week + elapsed/starDaySeconds*starDaySeconds, true
}

func calculateStarTotals(history []github.StarWeek, createdAt, at time.Time) (StarTotals, error) {
	if len(history) == 0 {
		return StarTotals{}, fmt.Errorf("missing star history")
	}
	today, valid := starDay(at, history[0].Week)
	if !valid {
		return StarTotals{}, fmt.Errorf("star history does not cover the current provider week")
	}
	days := make(map[int64]int64, len(history)*7)
	for _, week := range history {
		for index, count := range week.Days {
			days[week.Week+int64(index)*starDaySeconds] = count
		}
	}
	window := func(length int) *int64 {
		var total int64
		for offset := range length {
			start := today - int64(offset)*starDaySeconds
			count, exists := days[start]
			if !exists {
				// Before repository creation, absent days are known to have zero stars.
				if !createdAt.IsZero() && start+starDaySeconds <= createdAt.Unix() {
					continue
				}
				return nil
			}
			if count < 0 || count > math.MaxInt64-total {
				return nil
			}
			total += count
		}
		return &total
	}
	result := StarTotals{Today: window(1), Days7: window(7), Days30: window(30)}
	if result.Today == nil {
		return StarTotals{}, fmt.Errorf("current star count is unavailable")
	}
	return result, nil
}

func validPeriod(period string) bool {
	return period == "daily" || period == "weekly" || period == "monthly"
}
