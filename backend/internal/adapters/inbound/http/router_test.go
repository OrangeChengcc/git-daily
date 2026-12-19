package server

import (
	"context"
	"errors"
	authhttp "gitdaily/api/internal/contexts/auth/adapters/inbound/http"
	projectshttp "gitdaily/api/internal/contexts/catalog/adapters/inbound/http"
	dailyhttp "gitdaily/api/internal/contexts/discovery/adapters/inbound/http/daily"
	top100http "gitdaily/api/internal/contexts/discovery/adapters/inbound/http/top100"
	trendinghttp "gitdaily/api/internal/contexts/discovery/adapters/inbound/http/trending"
	favoriteshttp "gitdaily/api/internal/contexts/favorites/adapters/inbound/http"
	readmehttp "gitdaily/api/internal/contexts/readme/adapters/inbound/http"
	searchhttp "gitdaily/api/internal/contexts/search/adapters/inbound/http"
	statisticshttp "gitdaily/api/internal/contexts/statistics/adapters/inbound/http"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Registration must not execute use cases or require live storage connections.
func handlerFixtures() Handlers {
	return Handlers{
		Projects:   projectshttp.NewHandler(nil),
		Trending:   trendinghttp.NewTrendingHandler(nil, ""),
		Top100:     top100http.NewTop100Handler(nil),
		Daily:      dailyhttp.NewDailyHandler(nil),
		Auth:       authhttp.NewHandler(authhttp.Services{}, authhttp.Options{}),
		Favorites:  favoriteshttp.NewHandler(nil, nil, nil, nil, nil, ""),
		Readme:     readmehttp.NewHandler(nil),
		Statistics: statisticshttp.NewHandler(nil, nil, ""),
		Search:     searchhttp.NewHandler(nil),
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
		"GET /api/v1/trending/:period/feed.xml",
		"GET /api/v1/top100",
		"GET /api/v1/daily",
		"GET /api/v1/search",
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
