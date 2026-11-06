// Package httpx contains shared Gin transport configuration.
package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"
)

func NewRouter() *gin.Engine {
	r := gin.New()
	r.RedirectTrailingSlash = false
	r.RedirectFixedPath = false
	r.HandleMethodNotAllowed = true
	_ = r.SetTrustedProxies(nil)
	r.NoRoute(func(c *gin.Context) { c.String(http.StatusNotFound, "404 page not found\n") })
	return r
}

// Recovery logs a stack without dumping request headers or OAuth credentials.
func Recovery() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(io.Discard, func(c *gin.Context, _ any) {
		slog.Error("HTTP handler panicked", "method", c.Request.Method, "path", c.Request.URL.Path, "stack", string(debug.Stack()))
		c.AbortWithStatus(http.StatusInternalServerError)
	})
}

func RequestID(c *gin.Context) {
	id := c.GetHeader("X-Request-Id")
	if id == "" {
		var value [16]byte
		_, _ = rand.Read(value[:])
		id = hex.EncodeToString(value[:])
	}
	c.Set("requestID", id)
	c.Next()
}

// Timeout propagates cancellation to services and database queries. Like the
// previous transport, it does not run handlers in detached goroutines.
func Timeout(duration time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), duration)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
		if ctx.Err() == context.DeadlineExceeded && !c.Writer.Written() && c.Writer.Status() == http.StatusOK {
			c.Status(http.StatusGatewayTimeout)
		}
	}
}
