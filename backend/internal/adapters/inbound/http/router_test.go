package server

import (
	"context"
	"errors"
	statisticshttp "gitdaily/api/internal/contexts/analytics/statistics/adapters/http"
	projectshttp "gitdaily/api/internal/contexts/catalog/projects/adapters/http"
	sitehttp "gitdaily/api/internal/contexts/community/site/adapters/http"
	readmehttp "gitdaily/api/internal/contexts/content/readme/adapters/http"
	dailyhttp "gitdaily/api/internal/contexts/discovery/daily/adapters/http"
	top100http "gitdaily/api/internal/contexts/discovery/top100/adapters/http"
	trendinghttp "gitdaily/api/internal/contexts/discovery/trending/adapters/http"
	authhttp "gitdaily/api/internal/contexts/identity/auth/adapters/http"
	favoriteshttp "gitdaily/api/internal/contexts/personal_library/favorites/adapters/http"
	searchhttp "gitdaily/api/internal/contexts/search/search/adapters/http"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Registration must not execute use cases or require live storage connections.
func handlerFixtures() Handlers {
	return Handlers{
		Projects:       projectshttp.NewHandler(nil),
		Trending:       trendinghttp.NewTrendingHandler(nil),
		Top100:         top100http.NewTop100Handler(nil),
		Daily:          dailyhttp.NewDailyHandler(nil),
		Repository:     sitehttp.NewHandler(nil),
		RepositoryStar: sitehttp.NewStarHandler(nil, nil, ""),
		Auth:           authhttp.NewHandler(nil, authhttp.Options{}),
		Favorites:      favoriteshttp.NewHandler(nil, nil, ""),
		Readme:         readmehttp.NewHandler(nil),
		Statistics:     statisticshttp.NewHandler(nil, ""),
		Search:         searchhttp.NewHandler(nil),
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
