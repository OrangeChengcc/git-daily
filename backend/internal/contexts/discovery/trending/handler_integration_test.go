package trending_test

import (
	"context"
	"encoding/json"
	trendinghttp "gitdaily/api/internal/contexts/discovery/trending/adapters/http"
	"gitdaily/api/internal/contexts/discovery/trending/application"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gitdaily/api/internal/testutil"
)

func TestOfficialTrendingReadsOnlyItsBoard(t *testing.T) {
	store := &currentProjectStore{items: []application.Project{{ID: "second/repo"}, {ID: "first/repo"}}}
	at := time.Now()
	board := application.TrendingResult{Period: "daily", Page: 1, PageSize: 15, Total: 2, UpdatedAt: &at, Projects: []application.TrendingProject{
		{Project: application.Project{ID: "first/repo"}, Growth: 1}, {Project: application.Project{ID: "second/repo"}, Growth: 999},
	}}
	service := application.NewOfficialTrendingService(store, nil, nil, cachedBoard{board: board}, nil, time.Hour)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/trending?period=daily&page=50&pageSize=100", nil)
	recorder := httptest.NewRecorder()
	testutil.HTTP(trendinghttp.NewTrendingHandler(service).List)(recorder, request)
	var result trendinghttp.TrendingResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 200 || len(result.Projects) != 2 || result.Total != 2 || result.Projects[0].ID != "first/repo" || result.Page != 1 {
		t.Fatal("must return only source board order regardless of old pagination parameters", result)
	}
	recorder = httptest.NewRecorder()
	testutil.HTTP(trendinghttp.NewTrendingHandler(service).List)(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/trending?period=invalid", nil))
	if recorder.Code != 400 {
		t.Fatal("invalid period must return 400")
	}
}

type currentProjectStore struct {
	application.OfficialStore
	items []application.Project
}

func (s *currentProjectStore) ProjectsByIDs(context.Context, []string) ([]application.Project, error) {
	return s.items, nil
}

type cachedBoard struct {
	application.Cache
	board application.TrendingResult
}

func (c cachedBoard) Load(_ context.Context, period string) (application.TrendingResult, error) {
	if c.board.Period == period {
		return c.board, nil
	}
	return application.TrendingResult{}, application.ErrNotFound
}
