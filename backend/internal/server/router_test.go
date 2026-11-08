package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitdaily/api/internal/auth"
	projectdaily "gitdaily/api/internal/daily"
	"gitdaily/api/internal/favorites"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/readme"
	"gitdaily/api/internal/search"
	"gitdaily/api/internal/site"
	"gitdaily/api/internal/statistics"
	projecttop100 "gitdaily/api/internal/top100"
	projecttrending "gitdaily/api/internal/trending"
)

// Registration must not execute use cases or require live storage connections.
func handlerFixtures() Handlers {
	return Handlers{
		Projects:       projects.NewHandler(nil),
		Trending:       projecttrending.NewTrendingHandler(nil),
		Top100:         projecttop100.NewTop100Handler(nil),
		Daily:          projectdaily.NewDailyHandler(nil),
		Repository:     site.NewHandler(nil),
		RepositoryStar: site.NewStarHandler(nil, nil, ""),
		Auth:           auth.NewHandler(nil, auth.Options{}),
		Favorites:      favorites.NewHandler(nil, nil, ""),
		Readme:         readme.NewHandler(nil),
		Statistics:     statistics.NewHandler(nil, ""),
		Search:         search.NewHandler(nil),
	}
}

func TestPublicRouteContract(t *testing.T) {
	router := NewRouter(handlerFixtures(), func(context.Context) error { return nil })
	routes := map[string]bool{}
	for _, route := range router.Routes() {
		routes[route.Method+" "+route.Path] = true
	}
	want := []string{
		"GET /healthz",
		"GET /readyz",
		"GET /api/v1/projects",
		"GET /api/v1/trending",
		"GET /api/v1/top100",
		"GET /api/v1/daily",
		"GET /api/v1/site/repository",
		"GET /api/v1/site/repository/star",
		"PUT /api/v1/site/repository/star",
		"GET /api/v1/search",
		"GET /api/v1/search/inspirations",
		"GET /api/auth/github",
		"GET /api/auth/github/callback",
		"GET /api/auth/me",
		"POST /api/auth/logout",
		"GET /api/v1/me/favorites/",
		"GET /api/v1/me/favorites",
		"PUT /api/v1/me/favorites/",
		"PUT /api/v1/me/favorites",
		"DELETE /api/v1/me/favorites/",
		"DELETE /api/v1/me/favorites",
		"POST /api/v1/me/favorites/sync",
		"GET /api/v1/me/favorites/projects",
		"GET /api/v1/projects/:owner/:repo",
		"GET /api/v1/projects/:owner/:repo/readme-media",
		"GET /api/stats",
		"GET /api/stats/visit-token",
		"POST /api/stats/visits",
	}
	for _, route := range want {
		if !routes[route] {
			t.Errorf("missing public route: %s", route)
		}
	}
	if len(routes) != len(want) {
		t.Errorf("unexpected public routes: got %d, want %d; %v", len(routes), len(want), routes)
	}
}

func TestHealthAndReadiness(t *testing.T) {
	calls := 0
	router := NewRouter(handlerFixtures(), func(ctx context.Context) error {
		calls++
		if _, ok := ctx.Deadline(); !ok {
			t.Error("readiness check must have a timeout")
		}
		return errors.New("private connection details")
	})
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"/healthz", http.StatusOK},
		{"/readyz", http.StatusServiceUnavailable},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.status || strings.Contains(w.Body.String(), "private") {
			t.Errorf("unexpected probe response: %s %d %s", tc.path, w.Code, w.Body.String())
		}
	}
	if calls != 1 {
		t.Fatal("liveness must not contact infrastructure")
	}
}
