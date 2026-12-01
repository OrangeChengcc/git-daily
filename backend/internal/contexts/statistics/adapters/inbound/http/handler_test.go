package http

import (
	"context"
	"encoding/json"
	"errors"
	"gitdaily/api/internal/contexts/statistics/application/getstatistics"
	"gitdaily/api/internal/testutil"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type FakeStore struct {
	Recorded []string
	fail     bool
}

func (s *FakeStore) Get(context.Context) (getstatistics.Totals, error) {
	if s.fail {
		return getstatistics.Totals{}, errors.New("private database details")
	}
	return getstatistics.Totals{TotalVisits: 10, TotalRegisteredUsers: 3}, nil
}

func (s *FakeStore) IncrementVisit(context.Context) error {
	s.Recorded = append(s.Recorded, "visit")
	return nil
}

func TestStatisticsHTTP(t *testing.T) {
	store := &FakeStore{}
	get, record := testServices(store, acceptingDeduplicator{}, nil)
	h := NewHandler(get, record, "https://gitdaily.example")
	w := httptest.NewRecorder()
	testutil.HTTP(h.Get)(w, httptest.NewRequest("GET", "/api/stats", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"totalRegisteredUsers":3`) || w.Header().Get("Cache-Control") != "no-store" || len(store.Recorded) != 0 {
		t.Fatal("reading stats must not count a visit", w.Body.String())
	}
	for _, tc := range []struct {
		name, origin, site, contentType, body string
		status                                int
	}{
		{"valid", "https://gitdaily.example", "same-origin", "application/json", `{"visitId":"c0a039b0-9454-4572-85c4-927fef5e59f5"}`, 200},
		{"missing-origin", "", "", "application/json", `{}`, 403},
		{"foreign-origin", "https://evil.example", "", "application/json", `{}`, 403},
		{"cross-site", "https://gitdaily.example", "cross-site", "application/json", `{}`, 403},
		{"wrong-content-type", "https://gitdaily.example", "", "text/plain", `{}`, 415},
		{"bad-id", "https://gitdaily.example", "", "application/json", `{"visitId":"invalid"}`, 400},
		{"missing-id", "https://gitdaily.example", "", "application/json", `{}`, 400},
		{"extra-field", "https://gitdaily.example", "", "application/json", `{"visitId":"c0a039b0-9454-4572-85c4-927fef5e59f5","userId":"not-collected"}`, 400},
		{"extra-json", "https://gitdaily.example", "", "application/json", `{"visitId":"c0a039b0-9454-4572-85c4-927fef5e59f5"} {}`, 400},
		{"oversized", "https://gitdaily.example", "", "application/json", `{"visitId":"` + strings.Repeat("a", 2000) + `"}`, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(store.Recorded)
			r := httptest.NewRequest("POST", "/api/stats/visits", strings.NewReader(tc.body))
			if tc.name == "valid" {
				tokenReply := httptest.NewRecorder()
				testutil.HTTP(h.VisitToken)(tokenReply, httptest.NewRequest("GET", "/api/stats/visit-token?visitId=c0a039b0-9454-4572-85c4-927fef5e59f5", nil))
				var token VisitTokenResponse
				if err := json.Unmarshal(tokenReply.Body.Bytes(), &token); err != nil {
					t.Fatal(err)
				}
				r = httptest.NewRequest("POST", "/api/stats/visits", strings.NewReader(`{"visitId":"c0a039b0-9454-4572-85c4-927fef5e59f5","visitToken":"`+token.VisitToken+`"}`))
				r.AddCookie(tokenReply.Result().Cookies()[0])
			}
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			r.Header.Set("Content-Type", tc.contentType)
			w := httptest.NewRecorder()
			testutil.HTTP(h.RecordVisit)(w, r)
			if w.Code != tc.status {
				t.Fatal("unexpected status", w.Code, w.Body.String())
			}
			if tc.status != 200 && len(store.Recorded) != before {
				t.Fatal("invalid request counted")
			}
		})
	}
	store.fail = true
	w = httptest.NewRecorder()
	testutil.HTTP(h.Get)(w, httptest.NewRequest(http.MethodGet, "/api/stats", nil))
	if w.Code != 503 || strings.Contains(w.Body.String(), "private") {
		t.Fatal("unsafe error response", w.Body.String())
	}
}
