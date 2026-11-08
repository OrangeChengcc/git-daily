package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"gitdaily/api/internal/auth"
	projectdaily "gitdaily/api/internal/daily"
	"gitdaily/api/internal/favorites"
	"gitdaily/api/internal/httpx"
	"gitdaily/api/internal/projects"
	"gitdaily/api/internal/readme"
	"gitdaily/api/internal/search"
	"gitdaily/api/internal/site"
	"gitdaily/api/internal/statistics"
	projecttop100 "gitdaily/api/internal/top100"
	projecttrending "gitdaily/api/internal/trending"

	"github.com/gin-gonic/gin"
)

type Handlers struct {
	Projects       *projects.Handler
	Trending       *projecttrending.TrendingHandler
	Top100         *projecttop100.Top100Handler
	Daily          *projectdaily.DailyHandler
	Repository     *site.Handler
	Auth           *auth.Handler
	Favorites      *favorites.Handler
	Readme         *readme.Handler
	Statistics     *statistics.Handler
	RepositoryStar *site.StarHandler
	Search         *search.Handler
}

func NewRouter(h Handlers, ready func(context.Context) error, protection ...gin.HandlerFunc) *gin.Engine {
	router := httpx.NewRouter()
	router.Use(httpx.RequestID)
	router.Use(httpx.Recovery())
	router.Use(protection...)
	router.GET("/healthz", func(c *gin.Context) {
		w := c.Writer
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	router.GET("/readyz", func(c *gin.Context) {
		w, r := c.Writer, c.Request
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
	router.GET("/api/v1/projects", httpx.Timeout(5*time.Second), h.Projects.List)
	router.GET("/api/v1/trending", httpx.Timeout(5*time.Second), h.Trending.List)
	router.GET("/api/v1/top100", httpx.Timeout(5*time.Second), h.Top100.List)
	router.GET("/api/v1/daily", httpx.Timeout(5*time.Second), h.Daily.List)
	router.GET("/api/v1/site/repository", httpx.Timeout(5*time.Second), h.Repository.Get)
	router.GET("/api/v1/site/repository/star", httpx.Timeout(6*time.Second), h.RepositoryStar.Get)
	router.PUT("/api/v1/site/repository/star", httpx.Timeout(6*time.Second), h.RepositoryStar.Put)
	router.GET("/api/v1/search", httpx.Timeout(10*time.Second), h.Search.Search)
	router.GET("/api/v1/search/inspirations", httpx.Timeout(5*time.Second), h.Search.Inspirations)
	h.Auth.RegisterRoutes(router.Group("/api/auth"))
	h.Favorites.RegisterRoutes(router.Group("/api/v1/me/favorites", httpx.Timeout(5*time.Second)))
	router.GET("/api/v1/projects/:owner/:repo", httpx.Timeout(5*time.Second), h.Readme.Detail)
	router.GET("/api/v1/projects/:owner/:repo/readme-media", httpx.Timeout(5*time.Second), h.Readme.Media)
	router.GET("/api/stats", httpx.Timeout(5*time.Second), h.Statistics.Get)
	router.GET("/api/stats/visit-token", httpx.Timeout(5*time.Second), h.Statistics.VisitToken)
	router.POST("/api/stats/visits", httpx.Timeout(5*time.Second), h.Statistics.RecordVisit)
	return router
}
