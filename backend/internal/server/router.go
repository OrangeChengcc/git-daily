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

func NewRouter(service *projects.Service, trending *projects.OfficialTrendingService, top100 *projects.Top100Service, repository *site.Service, ready func(context.Context) error, login *auth.Handler, favorite *favorites.Handler, readmeHandler *readme.Handler, stats *statistics.Handler, repositoryStar *site.StarHandler, searchService *search.Service) http.Handler {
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
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/projects", service.Handler)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/trending", trending.Handler)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/top100", top100.Handler)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/site/repository", repository.Handler)
	router.With(middleware.Timeout(6*time.Second)).Get("/api/v1/site/repository/star", repositoryStar.Get)
	router.With(middleware.Timeout(6*time.Second)).Put("/api/v1/site/repository/star", repositoryStar.Put)
	router.With(middleware.Timeout(10*time.Second)).Get("/api/v1/search", searchService.Handler)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/search/inspirations", searchService.Inspirations)
	router.Mount("/api/auth", login.Routes())
	router.With(middleware.Timeout(5*time.Second)).Mount("/api/v1/me/favorites", favorite.Routes())
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/projects/{owner}/{repo}", readmeHandler.Detail)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/v1/projects/{owner}/{repo}/readme-media", readmeHandler.Media)
	router.With(middleware.Timeout(5*time.Second)).Get("/api/stats", stats.Get)
	router.With(middleware.Timeout(5*time.Second)).Post("/api/stats/visits", stats.RecordVisit)
	return router
}
