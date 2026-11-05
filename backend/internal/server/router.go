package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"gitdaily/api/internal/auth"
	"gitdaily/api/internal/favorites"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/readme"
	"gitdaily/api/internal/search"
	"gitdaily/api/internal/site"
	"gitdaily/api/internal/statistics"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type Handlers struct {
	Projects       *projects.Handler
	Trending       *projects.TrendingHandler
	Top100         *projects.Top100Handler
	Repository     *site.Handler
	Auth           *auth.Handler
	Favorites      *favorites.Handler
	Readme         *readme.Handler
	Statistics     *statistics.Handler
	RepositoryStar *site.StarHandler
	Search         *search.Handler
}

func NewRouter(h Handlers, ready func(context.Context) error) http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(middleware.Recoverer)
	router.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	router.Get("/readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Second)
		defer cancel()
		w.Header().Set("Content-Type", "application/json")
		if ready(ctx) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{"status": "unavailable"})
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/projects", h.Projects.List)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/trending", h.Trending.List)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/top100", h.Top100.List)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/site/repository", h.Repository.Get)
	router.With(middleware.Timeout(6*time.Second)).Get("/api/v1/site/repository/star", h.RepositoryStar.Get)
	router.With(middleware.Timeout(6*time.Second)).Put("/api/v1/site/repository/star", h.RepositoryStar.Put)
	router.With(middleware.Timeout(10*time.Second)).Get("/api/v1/search", h.Search.Search)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/search/inspirations", h.Search.Inspirations)
	router.Mount("/api/auth", h.Auth.Routes())
	router.With(middleware.Timeout(5*time.Second)).Mount("/api/v1/me/favorites", h.Favorites.Routes())
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/projects/{owner}/{repo}", h.Readme.Detail)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/projects/{owner}/{repo}/readme-media", h.Readme.Media)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/stats", h.Statistics.Get)
	router.With(middleware.Timeout(5*time.Second)).Post("/api/stats/visits", h.Statistics.RecordVisit)
	return router
}
