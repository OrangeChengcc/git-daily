package site

import (
	"context"
	"encoding/json"
	"errors"
	"gitdaily/api/internal/adapters/outbound/github"
	authhttp "gitdaily/api/internal/contexts/identity/auth/adapters/http"
	authapp "gitdaily/api/internal/contexts/identity/auth/application"
	starsapp "gitdaily/api/internal/contexts/identity/stars/application"

	modulehttp "gitdaily/api/internal/contexts/community/site/adapters/http"

	application "gitdaily/api/internal/contexts/community/site/application"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

type starTestSessions struct {
	authapp.Store
	err error
}

func (s *starTestSessions) GetSession(context.Context, string) (authapp.Session, error) {
	return authapp.Session{UserID: "current-user", ExpiresAt: time.Now().Add(time.Hour)}, s.err
}

type starTestUsers struct{ authapp.Users }

func (starTestUsers) Get(_ context.Context, id string) (authapp.User, error) {
	return authapp.User{ID: id}, nil
}

type starTestTokens struct {
	authapp.TokenStore
	token   authapp.GitHubToken
	revoked bool
}

func (s *starTestTokens) GetGitHubToken(_ context.Context, id string) (authapp.GitHubToken, error) {
	if id != "current-user" {
		return authapp.GitHubToken{}, authapp.ErrNotFound
	}
	return s.token, nil
}

func (s *starTestTokens) RevokeGitHubToken(context.Context, string) error {
	s.revoked = true
	return nil
}

type starTestInvalidator struct {
	calls int
	err   error
}

func (s *starTestInvalidator) Invalidate(context.Context) error { s.calls++; return s.err }

// Exercise real session resolution, Star service and HTTP calls. Only storage
// and the external GitHub server are substituted; no real account is modified.
func TestStarHandlerSessionToGitHub(t *testing.T) {
	starred, reads, writes := false, 0, 0
	upstreamStatus := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user/starred/"+application.RepositoryID || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer user-token" {
			t.Error("unexpected repository or token source")
			w.WriteHeader(500)
			return
		}
		if upstreamStatus != 0 {
			if upstreamStatus == 429 {
				w.Header().Set("Retry-After", "3")
			}
			w.WriteHeader(upstreamStatus)
			return
		}
		if r.Method == http.MethodGet {
			reads++
			if !starred {
				w.WriteHeader(404)
				return
			}
		} else if r.Method == http.MethodPut {
			writes++
			starred = true
		} else {
			t.Error("unexpected GitHub method")
		}
		w.WriteHeader(204)
	}))
	defer upstream.Close()
	client, err := github.NewStarClient(upstream.URL, "")
	if err != nil {
		t.Fatal(err)
	}
	tokens := &starTestTokens{token: authapp.GitHubToken{AccessToken: "user-token", Scopes: []string{"public_repo"}}}
	sessions := &starTestSessions{}
	login := authhttp.NewHandler(authapp.NewService(starTestUsers{}, sessions, nil, nil, time.Hour), authhttp.Options{AppBaseURL: "http://localhost:8766"})
	invalidator := &starTestInvalidator{}
	h := modulehttp.NewStarHandler(login, application.NewStarService(starsapp.NewService(tokens, nil, client), invalidator), "http://localhost:8766")
	router := gin.New()
	router.GET("/api/v1/site/repository/star", h.Get)
	router.PUT("/api/v1/site/repository/star", h.Put)
	request := func(method, origin string, cookie bool, site string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "/api/v1/site/repository/star", nil)
		if cookie {
			r.AddCookie(&http.Cookie{Name: "gitdaily_session", Value: strings.Repeat("A", 43)})
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if site != "" {
			r.Header.Set("Sec-Fetch-Site", site)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Error("user response is cacheable")
		}
		if strings.Contains(w.Body.String(), "user-token") {
			t.Error("token leaked")
		}
		return w
	}
	assertCode := func(w *httptest.ResponseRecorder, status int, code string) {
		t.Helper()
		var body modulehttp.StarError
		if w.Code != status || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Code != code {
			t.Fatalf("response = %d %s, want %d %s", w.Code, w.Body.String(), status, code)
		}
	}
	assertCode(request("GET", "", false, ""), 401, "login_required")
	assertCode(request("PUT", "http://localhost:8766", false, ""), 401, "login_required")
	assertCode(request("PUT", "https://attacker.invalid", true, ""), 403, "origin_rejected")
	assertCode(request("PUT", "", true, ""), 403, "origin_rejected")
	assertCode(request("PUT", "http://localhost:8766", true, "cross-site"), 403, "origin_rejected")
	if reads != 0 || writes != 0 {
		t.Fatal("rejected request reached GitHub")
	}
	if w := request("GET", "", true, ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"starred":false}` {
		t.Fatal(w.Code, w.Body.String())
	}
	for range 2 {
		if w := request("PUT", "http://localhost:8766", true, "same-origin"); w.Code != 204 || w.Body.Len() != 0 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	if writes != 2 || invalidator.calls != 2 || !starred {
		t.Fatal("idempotent Star or invalidation failed")
	}
	if w := request("GET", "", true, ""); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"starred":true}` {
		t.Fatal(w.Code, w.Body.String())
	}
	invalidator.err = errors.New("Redis down")
	if w := request("PUT", "http://localhost:8766", true, ""); w.Code != 204 {
		t.Fatal("cache failure hid successful Star", w.Code)
	}
	sessions.err = errors.New("Redis session unavailable")
	assertCode(request("GET", "", true, ""), 503, "auth_unavailable")
	sessions.err = nil
	tokens.token.Scopes = nil
	before := writes
	assertCode(request("PUT", "http://localhost:8766", true, ""), 409, "github_reauthorization_required")
	if writes != before {
		t.Fatal("scope check did not stop write")
	}
	tokens.token.Scopes = []string{"public_repo"}
	for _, test := range []struct {
		upstream, status int
		code             string
	}{
		{403, 409, "github_permission_required"}, {429, 429, "github_rate_limited"}, {500, 503, "github_unavailable"}, {401, 409, "github_reauthorization_required"},
	} {
		upstreamStatus = test.upstream
		before := invalidator.calls
		w := request("PUT", "http://localhost:8766", true, "")
		assertCode(w, test.status, test.code)
		if invalidator.calls != before {
			t.Fatal("failed Star invalidated public cache")
		}
		if test.upstream == 429 {
			seconds, _ := strconv.Atoi(w.Header().Get("Retry-After"))
			if seconds < 3 || seconds > 4 {
				t.Fatal("lost Retry-After", seconds)
			}
		}
		if test.upstream != 401 && tokens.revoked {
			t.Fatal("transient error revoked token")
		}
	}
	if !tokens.revoked {
		t.Fatal("GitHub 401 did not revoke rejected token")
	}
	upstreamStatus = 500
	assertCode(request("GET", "", true, ""), 503, "github_unavailable")
}
