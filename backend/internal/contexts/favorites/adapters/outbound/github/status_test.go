package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestIsStarredDistinguishesAbsenceFromFailure(t *testing.T) {
	for _, status := range []int{204, 404, 401, 403, 500} {
		t.Run(strconv.Itoa(status), func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "GET" || r.URL.Path != "/user/starred/owner/repo" || r.Header.Get("Authorization") != "Bearer user-token" {
					t.Error("wrong status query")
				}
				w.WriteHeader(status)
			}))
			defer server.Close()
			client, _ := NewStarClient(server.URL, "")
			starred, err := client.IsStarred(context.Background(), "user-token", "owner/repo")
			if status == 204 || status == 404 {
				if err != nil || starred != (status == 204) {
					t.Fatal("incorrect status", starred, err)
				}
			} else if err == nil {
				t.Fatal("failure misreported as not Starred")
			}
			if _, err := client.IsStarred(context.Background(), "user-token", "invalid"); err == nil || calls != 1 {
				t.Fatal("invalid repository reached GitHub")
			}
		})
	}
}

func TestStarSecondaryLimitUsesRetryHeader(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Retry-After", "120"); w.WriteHeader(403) }))
	defer server.Close()
	client, _ := NewStarClient(server.URL, "")
	_, err := client.IsStarred(context.Background(), "user-token", "owner/repo")
	var limit *RateLimitError
	if !errors.As(err, &limit) || time.Until(limit.RetryAt) < 120*time.Second {
		t.Fatal("secondary limit treated as permission failure", err)
	}
}
