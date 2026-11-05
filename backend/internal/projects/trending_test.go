package projects

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"gitdaily/api/internal/github"
	db "gitdaily/api/internal/platform/postgres/sqlc"
)

func testStarHistory(week int64, weeks int) []github.StarWeek {
	history := make([]github.StarWeek, weeks)
	for i := range history {
		history[i] = github.StarWeek{Week: week - int64(i)*7*starDaySeconds, Total: 28, Days: []int64{1, 2, 3, 4, 5, 6, 7}}
	}
	return history
}

func TestStarWindowsRespectProviderBoundaryAndCoverage(t *testing.T) {
	// A non-UTC boundary, just after Sunday starts: thirty days require six weeks.
	week := time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC).Unix()
	now := time.Unix(week+60, 0)
	result, err := calculateStarTotals(testStarHistory(week, 6), time.Time{}, now)
	if err != nil || *result.Today != 1 || *result.Days7 != 28 || *result.Days30 != 120 {
		t.Fatal("incorrect day-anchored rolling windows", result, err)
	}
	partial, err := calculateStarTotals(testStarHistory(week, 1), time.Time{}, now)
	if err != nil || *partial.Today != 1 || partial.Days7 != nil || partial.Days30 != nil {
		t.Fatal("missing history must not become zero", partial, err)
	}
	young, err := calculateStarTotals(testStarHistory(week, 1), now, now)
	if err != nil || *young.Days7 != 1 || *young.Days30 != 1 {
		t.Fatal("days preceding repository creation are known zero", young, err)
	}
	if _, err := calculateStarTotals(testStarHistory(week-7*starDaySeconds, 6), time.Time{}, now); err == nil {
		t.Fatal("must reject history missing the current week")
	}
	if _, err := calculateStarTotals(testStarHistory(week+7*starDaySeconds, 6), time.Time{}, now); err == nil {
		t.Fatal("must reject future history")
	}
}

type fakeTrendingStore struct {
	mutex           sync.Mutex
	rows            []db.ListTrendingProjectsRow
	candidates      []db.ProjectCatalog
	err             error
	locked          bool
	saves, failures int
}

func (s *fakeTrendingStore) ListTrendingProjects(context.Context) ([]db.ListTrendingProjectsRow, error) {
	return s.rows, s.err
}

func (s *fakeTrendingStore) CountTrendingCandidates(context.Context) (int64, error) {
	return int64(len(s.rows)), s.err
}

func (s *fakeTrendingStore) ListStarSyncCandidates(context.Context, time.Time) ([]StarSyncCandidate, error) {
	items := make([]StarSyncCandidate, 0, len(s.candidates))
	for _, v := range s.candidates {
		path := v.ID
		if v.GithubFullName.Valid && v.GithubFullName.String != "" {
			path = v.GithubFullName.String
		}
		items = append(items, StarSyncCandidate{ID: v.ID, Repository: path, CreatedAt: v.GithubCreatedAt.Time})
	}
	return items, s.err
}

func (s *fakeTrendingStore) TryStarSyncLock(context.Context) (func(), bool, error) {
	return func() {}, !s.locked, s.err
}

func (s *fakeTrendingStore) SaveStarHistory(context.Context, string, []github.StarWeek, StarTotals, time.Time) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.saves++
	return nil
}

func (s *fakeTrendingStore) MarkStarSyncFailed(context.Context, string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.failures++
	return nil
}

type fakeStarClient struct{ err error }

func (c fakeStarClient) GetStarHistory(context.Context, string) ([]github.StarWeek, error) {
	return nil, c.err
}

func TestStarSyncFailureAndRateLimitPreserveGoodData(t *testing.T) {
	for _, limited := range []bool{false, true} {
		store := &fakeTrendingStore{candidates: []db.ProjectCatalog{{ID: "owner/repo"}}}
		var upstreamErr error = errors.New("upstream failed")
		if limited {
			upstreamErr = &github.RateLimitError{RetryAt: time.Now().Add(time.Hour)}
		}
		err := NewTrendingService(store, fakeStarClient{err: upstreamErr}, time.Hour).Sync(context.Background())
		if err == nil || store.saves != 0 || (!limited && store.failures != 1) || (limited && store.failures != 0) {
			t.Fatal("failed sync must preserve totals and stop on rate limit", err, store)
		}
	}
	store := &fakeTrendingStore{locked: true, candidates: []db.ProjectCatalog{{ID: "owner/repo"}}}
	if err := NewTrendingService(store, nil, time.Hour).Sync(context.Background()); err != nil {
		t.Fatal("held lock must skip upstream", err)
	}
}
