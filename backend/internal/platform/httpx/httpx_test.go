package httpx

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestTimeoutCancelsRequestAndReturnsGatewayTimeout(t *testing.T) {
	router := NewRouter()
	router.GET("/slow", Timeout(time.Millisecond), func(c *gin.Context) {
		<-c.Request.Context().Done()
		if c.Request.Context().Err() != context.DeadlineExceeded {
			t.Error("handler must receive deadline cancellation")
		}
	})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/slow", nil))
	if response.Code != http.StatusGatewayTimeout {
		t.Fatal("unanswered timed-out request", response.Code)
	}
}

func TestRouterPreservesPathsAndDoesNotTrustForwardedClientIP(t *testing.T) {
	router := NewRouter()
	router.Use(RequestID)
	router.GET("/probe", func(c *gin.Context) {
		if c.ClientIP() != "192.0.2.1" {
			t.Error("forwarded IP must require explicit proxy trust")
		}
		if c.GetString("requestID") != "caller-request-id" {
			t.Error("request ID must reach the handler")
		}
		c.Status(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/probe", nil)
	request.RemoteAddr = "192.0.2.1:1234"
	request.Header.Set("X-Forwarded-For", "203.0.113.10")
	request.Header.Set("X-Request-Id", "caller-request-id")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatal(response.Code)
	}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/probe/", nil))
	if response.Code != http.StatusNotFound || response.Header().Get("Location") != "" {
		t.Fatal("paths must not redirect automatically", response.Code)
	}
	response = httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/probe", nil))
	if response.Code != http.StatusMethodNotAllowed {
		t.Fatal("wrong method must remain 405", response.Code)
	}
}

func TestRecoveryReturnsInternalServerError(t *testing.T) {
	router := NewRouter()
	router.Use(Recovery())
	router.GET("/panic", func(*gin.Context) { panic("fixture panic") })
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if response.Code != http.StatusInternalServerError || response.Body.Len() != 0 {
		t.Fatal("panic details must not reach the client", response.Code, response.Body.String())
	}
}
