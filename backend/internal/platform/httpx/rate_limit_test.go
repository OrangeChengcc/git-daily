package httpx

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type quotaFixture struct {
	retry            time.Duration
	err              error
	identity, bucket string
}

func (q *quotaFixture) Allow(_ context.Context, bucket, identity string, _ int, _ int, _ time.Duration) (time.Duration, error) {
	q.bucket, q.identity = bucket, identity
	return q.retry, q.err
}
func TestPublicQuotaRejectsBeforeUseCaseAndIgnoresForgedForwarding(t *testing.T) {
	for _, tc := range []struct {
		retry  time.Duration
		err    error
		status int
	}{{time.Minute, nil, 429}, {0, errors.New("redis offline"), 503}, {0, nil, 200}} {
		q := &quotaFixture{retry: tc.retry, err: tc.err}
		router := gin.New()
		router.Use(PublicRateLimit(q, nil))
		calls := 0
		router.GET("/api/v1/search", func(c *gin.Context) { calls++; c.Status(200) })
		r := httptest.NewRequest("GET", "/api/v1/search?q=unique", nil)
		r.RemoteAddr = "203.0.113.7:12345"
		r.Header.Set("X-Forwarded-For", "198.51.100.99")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != tc.status || q.identity != "203.0.113.7" || q.bucket != "search" {
			t.Fatal(w.Code, q)
		}
		if tc.status != 200 && (calls != 0 || w.Header().Get("Retry-After") == "") {
			t.Fatal("request reached expensive use case")
		}
	}
}
