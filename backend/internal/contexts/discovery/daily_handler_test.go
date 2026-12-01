package discovery

import (
	"context"
	"errors"
	http "gitdaily/api/internal/contexts/discovery/adapters/inbound/http/daily"
	listdaily "gitdaily/api/internal/contexts/discovery/application/queries/listdaily"
	"gitdaily/api/internal/testutil"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestDailyHandlerValidatesBeforeStorageAndSeparatesErrors(t *testing.T) {
	var reads atomic.Int32
	store := &dailyTestStore{read: func(ctx context.Context, date string) (listdaily.DailyResult, error) {
		reads.Add(1)
		return listdaily.DailyResult{Date: date, Projects: []listdaily.Project{}}, nil
	}}
	service := dailyTestService(store, nil)
	handler := testutil.HTTP(http.NewDailyHandler(service.Query()).List)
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
	store.read = func(context.Context, string) (listdaily.DailyResult, error) {
		return listdaily.DailyResult{}, errors.New("private storage failure")
	}
	w = httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/v1/daily", nil))
	if w.Code != 503 || w.Body.String() != "{\"error\":\"每日推荐暂时不可用\"}\n" {
		t.Fatal("database errors must not appear as missing publication or leak details", w.Code, w.Body.String())
	}
}
