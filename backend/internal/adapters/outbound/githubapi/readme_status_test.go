package githubapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNoReadmeOnlyAfterSuccessfulCommitLookup(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		commitStatus, readmeStatus int
		missing                    bool
	}{
		{"confirmed absent", 200, 404, true},
		{"repository absent", 404, 404, false},
		{"empty repository", 409, 404, false},
		{"readme permission failure", 200, 403, false},
		{"readme upstream failure", 200, 500, false},
		{"rate limited", 200, 429, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if strings.Contains(r.URL.Path, "/commits") {
					w.WriteHeader(tc.commitStatus)
					_, _ = fmt.Fprintf(w, `[{"sha":%q}]`, strings.Repeat("a", 40))
				} else {
					w.WriteHeader(tc.readmeStatus)
				}
			}))
			defer upstream.Close()
			_, err := NewClient(upstream.URL, "").GetREADME(context.Background(), "owner/repo")
			if errors.Is(err, ErrNoREADME) != tc.missing {
				t.Fatal("incorrect absent README classification", err)
			}
			if tc.commitStatus != 200 && calls != 1 {
				t.Fatal("failed commit must stop before README lookup", calls)
			}
		})
	}
}
