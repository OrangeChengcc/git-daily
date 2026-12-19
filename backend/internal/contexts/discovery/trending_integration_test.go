package discovery_test

import (
	"context"
	"encoding/json"
	trendinghttp "gitdaily/api/internal/contexts/discovery/adapters/inbound/http/trending"
	"gitdaily/api/internal/contexts/discovery/application/listtrending"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gitdaily/api/internal/testutil"
)

func TestOfficialTrendingReadsOnlyItsBoard(t *testing.T) {
	store := &currentProjectStore{items: []listtrending.Project{{ID: "second/repo"}, {ID: "first/repo"}}}
	at := time.Now()
	board := listtrending.TrendingResult{Period: "daily", Page: 1, PageSize: 15, Total: 2, UpdatedAt: &at, Projects: []listtrending.TrendingProject{
		{Project: listtrending.Project{ID: "first/repo"}, Growth: 1}, {Project: listtrending.Project{ID: "second/repo"}, Growth: 999},
	}}
	service := listtrending.New(store, cachedBoard{board: board}, time.Hour)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/trending?period=daily&page=50&pageSize=100", nil)
	recorder := httptest.NewRecorder()
	testutil.HTTP(trendinghttp.NewTrendingHandler(service, "https://gitdaily.test").List)(recorder, request)
	var result trendinghttp.TrendingResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if recorder.Code != 200 || len(result.Projects) != 2 || result.Total != 2 || result.Projects[0].ID != "first/repo" || result.Page != 1 {
		t.Fatal("must return only source board order regardless of old pagination parameters", result)
	}
	recorder = httptest.NewRecorder()
	testutil.HTTP(trendinghttp.NewTrendingHandler(service, "https://gitdaily.test").List)(recorder, httptest.NewRequest(http.MethodGet, "/api/v1/trending?period=invalid", nil))
	if recorder.Code != 400 {
		t.Fatal("invalid period must return 400")
	}
}

type currentProjectStore struct {
	listtrending.Store
	items []listtrending.Project
}

func (s *currentProjectStore) ProjectsByIDs(context.Context, []string) ([]listtrending.Project, error) {
	return s.items, nil
}

type cachedBoard struct {
	listtrending.Cache
	board listtrending.TrendingResult
}

func (c cachedBoard) Load(_ context.Context, period string) (listtrending.TrendingResult, error) {
	if c.board.Period == period {
		return c.board, nil
	}
	return listtrending.TrendingResult{}, listtrending.ErrNotFound
}
