package server

import (
	"context"
	"encoding/json"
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
	"gitdaily/api/internal/platform/httpx"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type Handlers struct {
	Projects       *projectshttp.Handler
	Trending       *trendinghttp.TrendingHandler
	Top100         *top100http.Top100Handler
	Daily          *dailyhttp.DailyHandler
	Repository     *sitehttp.Handler
	Auth           *authhttp.Handler
	Favorites      *favoriteshttp.Handler
	Readme         *readmehttp.Handler
	Statistics     *statisticshttp.Handler
	RepositoryStar *sitehttp.StarHandler
	Search         *searchhttp.Handler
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
