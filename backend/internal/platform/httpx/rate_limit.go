package httpx

import (
	"context"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type RequestLimiter interface {
	Allow(context.Context, string, string, int, int, time.Duration) (time.Duration, error)
}

func PublicRateLimit(limiter RequestLimiter, proxies []netip.Prefix) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := c.Request.URL.Path
		if !strings.HasPrefix(path, "/api/") {
			c.Next()
			return
		}
		identity := ClientIdentity(c.Request, proxies)
		bucket, perIP, global := "api", 120, 3000
		if path == "/api/v1/search" {
			bucket, perIP, global = "search", 20, 120
		}
		if path == "/api/stats/visits" || path == "/api/stats/visit-token" {
			bucket, perIP, global = "visits", 20, 600
		}
		if c.Request.Method != "GET" && strings.HasPrefix(path, "/api/v1/me/favorites") {
			bucket, perIP, global = "favorites-write", 10, 120
		}
		retry, err := limiter.Allow(c.Request.Context(), bucket, identity, perIP, global, time.Minute)
		if err != nil {
			c.Header("Retry-After", "5")
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "服务暂时不可用"})
			return
		}
		if retry > 0 {
			c.Header("Retry-After", strconv.Itoa(max(1, int(retry/time.Second))))
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "请求过于频繁，请稍后重试"})
			return
		}
		c.Next()
	}
}
