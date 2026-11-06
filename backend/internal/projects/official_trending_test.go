package projects

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gitdaily/api/internal/testutil"
)

func TestOfficialTrendingReadsOnlyItsBoard(t *testing.T) {
	service := NewOfficialTrendingService(nil, nil, nil, nil, nil, time.Hour)
	at := time.Now()
	service.boards["daily"] = TrendingResponse{Period: "daily", Page: 1, PageSize: 15, Total: 2, UpdatedAt: &at, Projects: []TrendingProject{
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
