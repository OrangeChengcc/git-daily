package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitdaily/api/internal/auth"
	"gitdaily/api/internal/favorites"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/readme"
	"gitdaily/api/internal/search"
	"gitdaily/api/internal/site"
	"gitdaily/api/internal/statistics"

	"github.com/go-chi/chi/v5"
)

// Registration must not execute use cases or require live storage connections.
func handlerFixtures() Handlers {
	return Handlers{
		Projects:       projects.NewHandler(nil),
		Trending:       projects.NewTrendingHandler(nil),
		Top100:         projects.NewTop100Handler(nil),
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
	err := chi.Walk(router.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		routes[method+" "+route] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /healthz",
		"GET /readyz",
		"GET /api/v1/projects",
		"GET /api/v1/trending",
		"GET /api/v1/top100",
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
		"PUT /api/v1/me/favorites/",
		"DELETE /api/v1/me/favorites/",
		"POST /api/v1/me/favorites/sync",
		"GET /api/v1/projects/{owner}/{repo}",
		"GET /api/v1/projects/{owner}/{repo}/readme-media",
		"GET /api/stats",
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
