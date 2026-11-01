package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStarHistoryRequestAndValidation(t *testing.T) {
	for _, test := range []struct {
		name, body string
		valid      bool
	}{
		{"valid", `[{"week":1792886400,"total":28,"days":[1,2,3,4,5,6,7]}]`, true},
		{"zero week", `[{"week":1792886400,"total":0,"days":[0,0,0,0,0,0,0]}]`, true},
		{"empty", `[]`, false},
		{"missing total", `[{"week":1792886400,"days":[0,0,0,0,0,0,0]}]`, false},
		{"null total", `[{"week":1792886400,"total":null,"days":[0,0,0,0,0,0,0]}]`, false},
		{"null day", `[{"week":1792886400,"total":0,"days":[0,0,0,0,0,0,null]}]`, false},
		{"short week", `[{"week":1792886400,"total":0,"days":[0]}]`, false},
		{"negative", `[{"week":1792886400,"total":0,"days":[0,0,0,0,0,1,-1]}]`, false},
		{"total mismatch", `[{"week":1792886400,"total":29,"days":[1,2,3,4,5,6,7]}]`, false},
		{"duplicate week", `[{"week":1792886400,"total":0,"days":[0,0,0,0,0,0,0]},{"week":1792886400,"total":0,"days":[0,0,0,0,0,0,0]}]`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/owner/repo/stargazers/history" || r.URL.Query().Get("per_page") != "6" || r.URL.Query().Get("page") != "1" || r.Header.Get("X-GitHub-Api-Version") != "2026-03-10" || r.Header.Get("Authorization") != "Bearer test-token" {
					t.Error("incorrect star-history request")
				}
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			_, err := NewClient(server.URL, "test-token").GetStarHistory(context.Background(), "owner/repo")
			if (err == nil) != test.valid {
				t.Fatalf("valid=%v, error=%v", test.valid, err)
			}
		})
	}
}

func TestStarHistoryRateLimitAndInvalidPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	client := NewClient(server.URL, "")
	_, err := client.GetStarHistory(context.Background(), "owner/repo")
	var limited *RateLimitError
	if !errors.As(err, &limited) {
		t.Fatal("must preserve structured rate-limit error", err)
	}
	if _, err := client.GetStarHistory(context.Background(), "../outside"); err == nil {
		t.Fatal("must reject invalid repository path")
	}
}
