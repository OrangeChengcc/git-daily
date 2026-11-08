package trending

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"gitdaily/api/internal/testutil"
)

type currentProjectStore struct {
	OfficialStore
	items []Project
	err   error
}

type savedBoardCache struct {
	Cache
	board TrendingResult
}

type blockingProjectStore struct {
	currentProjectStore
	calls   atomic.Int32
	started chan struct{}
	release chan struct{}
}

func (s *blockingProjectStore) ProjectsByIDs(ctx context.Context, ids []string) ([]Project, error) {
	s.calls.Add(1)
	select {
	case s.started <- struct{}{}:
	default:
	}
	select {
	case <-s.release:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	items := make([]Project, len(ids))
	for i, id := range ids {
		items[i] = Project{ID: id, Description: "current"}
	}
	return items, nil
}

func (c *savedBoardCache) Load(context.Context, string) (TrendingResult, error) {
	return c.board, nil
}

func (s *currentProjectStore) ProjectsByIDs(context.Context, []string) ([]Project, error) {
	return s.items, s.err
}

func TestOfficialTrendingReadsOnlyItsBoard(t *testing.T) {
	store := &currentProjectStore{items: []Project{{ID: "second/repo"}, {ID: "first/repo"}}}
	service := NewOfficialTrendingService(store, nil, nil, nil, nil, time.Hour)
	at := time.Now()
	service.boards["daily"] = TrendingResult{Period: "daily", Page: 1, PageSize: 15, Total: 2, UpdatedAt: &at, Projects: []TrendingProject{
		{Project: Project{ID: "first/repo"}, Growth: 1}, {Project: Project{ID: "second/repo"}, Growth: 999},
	}}
	request := httptest.NewRequest(http.MethodGet, "/api/v1/trending?period=daily&page=50&pageSize=100", nil)
	recorder := httptest.NewRecorder()
	testutil.HTTP(NewTrendingHandler(service).List)(recorder, request)
	var result TrendingResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 200 || len(result.Projects) != 2 || result.Total != 2 || result.Projects[0].ID != "first/repo" || result.Page != 1 {
		t.Fatal("must return only source board order regardless of old pagination parameters", result)
	}
	service.failed["daily"] = true
	last, err := service.List(context.Background(), "daily")
	if err != nil || !last.Unavailable || last.Projects[0].ID != "first/repo" {
		t.Fatal("failed refresh must retain prior official board", last, err)
	}
	empty, err := service.List(context.Background(), "monthly")
	if err != nil || !empty.Unavailable || len(empty.Projects) != 0 || empty.Projects == nil {
		t.Fatal("unsynced board must not fall back to the project pool", empty, err)
	}
	recorder = httptest.NewRecorder()
	testutil.HTTP(NewTrendingHandler(service).List)(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/trending?period=invalid", nil))
	if recorder.Code != 400 {
		t.Fatal("invalid period must return 400")
	}
}

func TestTrendingHydratesCurrentDescriptionsWithoutChangingSnapshot(t *testing.T) {
	ctx := context.Background()
	store := &currentProjectStore{items: []Project{{ID: "owner/repo", Description: "最新项目简介"}}}
	service := NewOfficialTrendingService(store, nil, nil, nil, nil, time.Hour)
	at := time.Now()
	service.boards["daily"] = TrendingResult{Period: "daily", UpdatedAt: &at, Total: 1, Projects: []TrendingProject{
		{Project: Project{ID: "owner/repo"}, Growth: 42, CalculatedAt: at},
	}}
	result, err := service.List(ctx, "daily")
	if err != nil || result.Projects[0].Description != "最新项目简介" || result.Projects[0].Growth != 42 || !result.Projects[0].CalculatedAt.Equal(at) {
		t.Fatal("current content must preserve the board", result, err)
	}
	if service.boards["daily"].Projects[0].Description != "" {
		t.Fatal("hydration mutated the shared snapshot")
	}
	store.items[0].Description = "再次更新简介"
	result, err = service.List(ctx, "daily")
	if err != nil || result.Projects[0].Description != "再次更新简介" {
		t.Fatal("memory cache hid a description update", result, err)
	}
	store.err = errors.New("catalog unavailable")
	result, err = service.List(ctx, "daily")
	if err != nil || !result.Unavailable || len(result.Projects) != 1 || result.Projects[0].Growth != 42 {
		t.Fatal("catalog failure must retain the published board", result, err)
	}
}

func TestTrendingHydratesBoardLoadedFromCache(t *testing.T) {
	at := time.Now()
	cache := &savedBoardCache{board: TrendingResult{Period: "weekly", UpdatedAt: &at, Total: 1, Projects: []TrendingProject{
		{Project: Project{ID: "owner/repo", Description: "旧的缓存简介"}, Growth: 123},
	}}}
	store := &currentProjectStore{items: []Project{{ID: "owner/repo", Description: "最新项目简介"}}}
	service := NewOfficialTrendingService(store, nil, nil, cache, nil, time.Hour)
	for range 2 {
		result, err := service.List(context.Background(), "weekly")
		if err != nil || result.Projects[0].Description != "最新项目简介" || result.Projects[0].Growth != 123 {
			t.Fatal("persistent and memory boards must use current content", result, err)
		}
	}
	if cache.board.Projects[0].Description != "旧的缓存简介" {
		t.Fatal("cache snapshot was modified")
	}
}

func TestTrendingCoalescesConcurrentHydration(t *testing.T) {
	at := time.Now()
	store := &blockingProjectStore{started: make(chan struct{}, 1), release: make(chan struct{})}
	service := NewOfficialTrendingService(store, nil, nil, nil, nil, time.Hour)
	service.boards["daily"] = TrendingResult{Period: "daily", UpdatedAt: &at, Total: 1, Projects: []TrendingProject{{Project: Project{ID: "owner/repo"}}}}
	results := make(chan error, 2)
	go func() { _, err := service.List(context.Background(), "daily"); results <- err }()
	<-store.started
	go func() { _, err := service.List(context.Background(), "daily"); results <- err }()
	time.Sleep(20 * time.Millisecond)
	close(store.release)
	if err := <-results; err != nil {
		t.Fatal(err)
	}
	if err := <-results; err != nil {
		t.Fatal(err)
	}
	if store.calls.Load() != 1 {
		t.Fatalf("expected one shared hydration, got %d", store.calls.Load())
	}
}
