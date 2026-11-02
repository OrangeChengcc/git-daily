package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStarPermissionFailureDoesNotInvalidateUserToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	client, err := NewStarClient(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	err = client.Star(context.Background(), "valid-user-token", "owner/repo")
	var permission PermissionError
	var unauthorized AuthorizationError
	if !errors.As(err, &permission) || errors.As(err, &unauthorized) {
		t.Fatal("missing write permission must not be treated as an invalid user token", err)
	}
}

func TestStarClientListAndMutate(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer user-token" || r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
			t.Error("missing user authorization headers")
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/user/starred":
			if r.URL.Query().Get("per_page") != "100" || r.URL.Query().Get("page") != "1" {
				t.Error("missing pagination parameters")
			}
			_ = json.NewEncoder(w).Encode([]map[string]any{{
				"starred_at": "2026-11-01T00:00:00Z",
				"repo":       map[string]any{"id": 42, "name": "repo", "full_name": "owner/repo", "topics": []string{}},
			}})
		case r.Method == http.MethodPut && r.URL.Path == "/user/starred/owner/repo":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && r.URL.Path == "/user/starred/owner/repo":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	client, err := NewStarClient(server.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	items, err := client.ListStarred(context.Background(), "user-token")
	if err != nil || len(items) != 1 || items[0].Repository.FullName != "owner/repo" || items[0].StarredAt.IsZero() {
		t.Fatalf("list starred: %#v, %v", items, err)
	}
	if err := client.Star(context.Background(), "user-token", "owner/repo"); err != nil {
		t.Fatal(err)
	}
	if err := client.Unstar(context.Background(), "user-token", "owner/repo"); err != nil {
		t.Fatal(err)
	}
}
