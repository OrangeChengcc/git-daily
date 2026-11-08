package daily

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gitdaily/api/internal/testutil"
)

type dailyTestStore struct {
	publicIDs func(context.Context, []string) ([]string, error)
	read      func(context.Context, string) (DailyResult, error)
	publish   func(context.Context, string, func([]DailyCandidate) []string) (DailyGenerationResult, error)
}

func (s *dailyTestStore) PublicProjectIDs(ctx context.Context, ids []string) ([]string, error) {
	if s.publicIDs != nil {
		return s.publicIDs(ctx, ids)
	}
	return ids, nil
}

func (s *dailyTestStore) ReadDaily(ctx context.Context, date string) (DailyResult, error) {
	return s.read(ctx, date)
}

func (s *dailyTestStore) PublishDaily(ctx context.Context, date string, choose func([]DailyCandidate) []string) (DailyGenerationResult, error) {
	return s.publish(ctx, date, choose)
}

func dailyTestService(store Store, cache Cache) *DailyService {
	s := NewDailyService(store, cache, "2026-11-06", 10)
	s.now = func() time.Time { return time.Date(2026, 11, 6, 21, 0, 0, 0, dailyLocation) }
	return s
}

func TestDailyStarBoundariesAndQuotas(t *testing.T) {
	for stars, want := range map[int64]int{0: -1, 999: -1, 1000: 0, 9999: 0, 10000: 1, 19999: 1, 20000: 2, 29999: 2, 30000: 3, 49999: 3, 50000: 4, 1000000: 4} {
		if got := dailyTier(stars); got != want {
			t.Errorf("%d stars: got tier %d, want %d", stars, got, want)
		}
	}
	for _, tc := range []struct {
		count int
		low   bool
		want  [5]int
	}{
		{10, true, [5]int{1, 2, 3, 2, 2}},
		{10, false, [5]int{0, 3, 3, 2, 2}},
		{15, true, [5]int{1, 3, 5, 3, 3}},
		{20, true, [5]int{1, 4, 7, 4, 4}},
		{20, false, [5]int{0, 6, 6, 4, 4}},
	} {
		t.Run(fmt.Sprintf("count=%d/low=%v", tc.count, tc.low), func(t *testing.T) {
			candidates := []DailyCandidate{}
			tiers := map[string]int{}
			for tier, stars := range []int64{1000, 10000, 20000, 30000, 50000} {
				if tier == 0 && !tc.low {
					continue
				}
				for i := range 30 {
					id := fmt.Sprintf("tier%d/repo%d", tier, i)
					candidates = append(candidates, DailyCandidate{ProjectID: id, Stars: stars})
					tiers[id] = tier
				}
			}
			selected := selectDailyCandidates(candidates, tc.count, func(int, func(int, int)) {})
			got := [5]int{}
			seen := map[string]bool{}
			for _, id := range selected {
				if seen[id] {
					t.Fatal("duplicate selection", id)
				}
				seen[id] = true
				got[tiers[id]]++
			}
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestDailyShortageDoesNotExceedLowTierCap(t *testing.T) {
	candidates := []DailyCandidate{{ProjectID: "ignored/repo", Stars: 999}}
	for i := range 20 {
		candidates = append(candidates, DailyCandidate{ProjectID: fmt.Sprintf("low/repo%d", i), Stars: 1000})
	}
	candidates = append(candidates, DailyCandidate{ProjectID: "high/a", Stars: 50000}, DailyCandidate{ProjectID: "high/b", Stars: 100000})
	got := selectDailyCandidates(candidates, 10, func(int, func(int, int)) {})
	if !reflect.DeepEqual(got, []string{"low/repo0", "high/a", "high/b"}) {
		t.Fatal("must publish fewer entries instead of repeating projects or overusing low tier", got)
	}
}

func TestDailyHandlerValidatesBeforeStorageAndSeparatesErrors(t *testing.T) {
	var reads atomic.Int32
	store := &dailyTestStore{read: func(ctx context.Context, date string) (DailyResult, error) {
		reads.Add(1)
		return DailyResult{Date: date, Projects: []Project{}}, nil
	}}
	service := dailyTestService(store, nil)
	handler := testutil.HTTP(NewDailyHandler(service).List)
	for _, query := range []string{"?date=", "?date=2026-11-06&date=2026-11-06", "?date=2026-11-05", "?date=2026-11-07", "?date=2026-02-30", "?date=2026-1-1", "?date=0000-01-01"} {
		w := httptest.NewRecorder()
		handler(w, httptest.NewRequest("GET", "/api/v1/daily"+query, nil))
		if w.Code != 400 {
			t.Fatalf("%s: got %d %s", query, w.Code, w.Body)
		}
	}
	if reads.Load() != 0 {
		t.Fatal("invalid dates must not reach storage")
	}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/v1/daily", nil))
	if w.Code != 200 || w.Body.String() != "{\"date\":\"2026-11-06\",\"today\":\"2026-11-06\",\"startDate\":\"2026-11-06\",\"projects\":[],\"unavailable\":false}\n" {
		t.Fatal("empty publication is a successful empty array", w.Code, w.Body.String())
	}
	store.read = func(context.Context, string) (DailyResult, error) {
		return DailyResult{}, errors.New("private storage failure")
	}
	w = httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/v1/daily", nil))
	if w.Code != 503 || w.Body.String() != "{\"error\":\"每日推荐暂时不可用\"}\n" {
		t.Fatal("database errors must not appear as missing publication or leak details", w.Code, w.Body.String())
	}
}

func TestDailySharedReadSurvivesCallerCancellation(t *testing.T) {
	var reads atomic.Int32
	release := make(chan struct{})
	completed := make(chan struct{})
	store := &dailyTestStore{read: func(ctx context.Context, date string) (DailyResult, error) {
		reads.Add(1)
		<-release
		defer close(completed)
		if err := ctx.Err(); err != nil {
			t.Error("caller cancellation must not cancel shared storage read", err)
		}
		return DailyResult{Date: date, Projects: []Project{}}, nil
	}}
	service := dailyTestService(store, nil)
	var callers sync.WaitGroup
	start := make(chan struct{})
	for range 20 {
		callers.Add(1)
		go func() {
			defer callers.Done()
			<-start
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			if _, err := service.List(ctx, ""); !errors.Is(err, context.DeadlineExceeded) {
				t.Error("caller should stop waiting at its deadline", err)
			}
		}()
	}
	close(start)
	callers.Wait()
	close(release)
	<-completed
	if reads.Load() != 1 {
		t.Fatal("concurrent misses must coalesce into one storage read", reads.Load())
	}
}

func TestDailyScheduleUsesShanghaiAndCalendarBoundaries(t *testing.T) {
	for _, tc := range []struct{ now, want string }{
		{"2026-11-06T16:00:00Z", "2026-11-07T00:05:00+08:00"},
		{"2026-11-06T16:05:00Z", "2026-11-08T00:05:00+08:00"},
		{"2026-12-31T15:59:00Z", "2027-01-01T00:05:00+08:00"},
	} {
		now, _ := time.Parse(time.RFC3339, tc.now)
		if got := nextDailyPublication(now).Format(time.RFC3339); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.now, got, tc.want)
		}
	}
}

type unavailableDailyCache struct{}

func (unavailableDailyCache) Get(context.Context, string) (DailyResult, string, error) {
	return DailyResult{}, "", errors.New("redis unavailable")
}
func (unavailableDailyCache) Set(context.Context, DailyResult, string) error {
	return errors.New("redis unavailable")
}
func (unavailableDailyCache) Invalidate(context.Context, string) error {
	return errors.New("redis unavailable")
}

func TestDailyRedisOutageDoesNotBlockReadsOrPublication(t *testing.T) {
	store := &dailyTestStore{
		read: func(_ context.Context, date string) (DailyResult, error) {
			return DailyResult{Date: date, Projects: []Project{{ID: "stable/repo"}}}, nil
		},
		publish: func(_ context.Context, date string, _ func([]DailyCandidate) []string) (DailyGenerationResult, error) {
			return DailyGenerationResult{Date: date, Count: 10, Created: true}, nil
		},
	}
	service := dailyTestService(store, unavailableDailyCache{})
	if result, err := service.List(context.Background(), ""); err != nil || len(result.Projects) != 1 {
		t.Fatal("Redis outage must fall back to persisted selection", result, err)
	}
	if result, err := service.GenerateToday(context.Background()); err != nil || !result.Created || result.Count != 10 {
		t.Fatal("Redis invalidation failure must not undo a committed publication", result, err)
	}
}

func TestDailySchedulerCatchesUpAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls atomic.Int32
	store := &dailyTestStore{publish: func(_ context.Context, date string, _ func([]DailyCandidate) []string) (DailyGenerationResult, error) {
		calls.Add(1)
		cancel()
		return DailyGenerationResult{Date: date, Count: 10, Created: true}, nil
	}}
	service := dailyTestService(store, nil)
	done := make(chan struct{})
	go func() {
		service.RunDailyScheduler(ctx)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("scheduler must stop promptly on cancellation")
	}
	if calls.Load() != 1 {
		t.Fatal("startup after publication time must catch up today", calls.Load())
	}
}

type savedDailyCache struct {
	unavailableDailyCache
	result DailyResult
}

func (c savedDailyCache) Get(context.Context, string) (DailyResult, string, error) {
	return c.result, "1", nil
}
func TestCachedDailyRevalidatesVisibilityAndFailsClosed(t *testing.T) {
	cache := savedDailyCache{result: DailyResult{Date: "2026-11-06", Projects: []Project{{ID: "public/repo"}, {ID: "private/repo"}}}}
	store := &dailyTestStore{publicIDs: func(context.Context, []string) ([]string, error) { return []string{"public/repo"}, nil }}
	service := dailyTestService(store, cache)
	result, err := service.List(context.Background(), "")
	if err != nil || len(result.Projects) != 1 || result.Projects[0].ID != "public/repo" || !result.Unavailable {
		t.Fatal("cached revoked recommendation escaped", result, err)
	}
	store.publicIDs = func(context.Context, []string) ([]string, error) { return nil, errors.New("database unavailable") }
	if result, err := service.List(context.Background(), ""); err == nil || len(result.Projects) != 0 {
		t.Fatal("visibility outage exposed snapshot", result, err)
	}
}
