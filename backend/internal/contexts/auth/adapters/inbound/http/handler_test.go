package http

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"gitdaily/api/internal/contexts/auth/application/beginlogin"
	"gitdaily/api/internal/contexts/auth/application/completelogin"
	"gitdaily/api/internal/contexts/auth/application/currentuser"
	"gitdaily/api/internal/contexts/auth/application/identity"
	"gitdaily/api/internal/contexts/auth/application/logout"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type memoryStore struct {
	flows      map[string]identity.Flow
	sessions   map[string]identity.Session
	fail       bool
	sessionErr error
	limitRetry time.Duration
	limitErr   error
}

func (s *memoryStore) AllowLogin(_ context.Context, _, _ string) (time.Duration, error) {
	return s.limitRetry, s.limitErr
}

func (s *memoryStore) SaveFlow(_ context.Context, state, browser string, flow identity.Flow) error {
	if s.fail {
		return errors.New("unavailable")
	}
	s.flows[state+browser] = flow
	return nil
}

func (s *memoryStore) ConsumeFlow(_ context.Context, state, browser string) (identity.Flow, error) {
	if s.fail {
		return identity.Flow{}, errors.New("unavailable")
	}
	flow, ok := s.flows[state+browser]
	if !ok {
		return identity.Flow{}, identity.ErrNotFound
	}
	delete(s.flows, state+browser)
	return flow, nil
}

func (s *memoryStore) SaveSession(_ context.Context, token string, session identity.Session, _ time.Duration) error {
	if s.fail {
		return errors.New("unavailable")
	}
	if s.sessionErr != nil {
		return s.sessionErr
	}
	s.sessions[token] = session
	return nil
}

func (s *memoryStore) ReplaceSession(ctx context.Context, previous, token string, session identity.Session, ttl time.Duration) error {
	if err := s.SaveSession(ctx, token, session, ttl); err != nil {
		return err
	}
	delete(s.sessions, previous)
	return nil
}

func (s *memoryStore) GetSession(_ context.Context, token string) (identity.Session, error) {
	if s.fail {
		return identity.Session{}, errors.New("unavailable")
	}
	session, ok := s.sessions[token]
	if !ok {
		return identity.Session{}, identity.ErrNotFound
	}
	return session, nil
}

func (s *memoryStore) DeleteSession(_ context.Context, token string) error {
	if s.fail {
		return errors.New("unavailable")
	}
	delete(s.sessions, token)
	return nil
}

type fakeUsers struct {
	user    identity.User
	saves   int
	fail    bool
	missing bool
}

func (u *fakeUsers) Upsert(_ context.Context, p identity.Profile) (identity.User, error) {
	if u.fail {
		return identity.User{}, errors.New("unavailable")
	}
	u.saves++
	u.user.GitHubID, u.user.GitHubLogin = p.ID, p.Login
	return u.user, nil
}

func (u *fakeUsers) Get(_ context.Context, _ string) (identity.User, error) {
	if u.fail {
		return identity.User{}, errors.New("unavailable")
	}
	if u.missing {
		return identity.User{}, identity.ErrNotFound
	}
	return u.user, nil
}

type fakeOAuth struct {
	calls    int
	verifier string
	fail     bool
	err      error
}

func (o *fakeOAuth) AuthorizationURL(state, challenge string) string {
	return "https://github.com/login/oauth/authorize?" + url.Values{"state": {state}, "code_challenge": {challenge}}.Encode()
}

func (o *fakeOAuth) Authenticate(_ context.Context, code, verifier string) (identity.Profile, error) {
	o.calls++
	o.verifier = verifier
	if o.err != nil {
		return identity.Profile{}, o.err
	}
	if o.fail || code != "test-code" {
		return identity.Profile{}, errors.New("rejected")
	}
	return identity.Profile{ID: 123, Login: "octocat"}, nil
}

func testHandler() (*Handler, *memoryStore, *fakeUsers, *fakeOAuth) {
	s := &memoryStore{flows: map[string]identity.Flow{}, sessions: map[string]identity.Session{}}
	u := &fakeUsers{user: identity.User{ID: "eef10808-a52f-4826-bac0-d8552c58da50", RegistrationNumber: 1}}
	o := &fakeOAuth{}
	return NewHandler(newServices(u, s, o, nil, 7*24*time.Hour), Options{AppBaseURL: "http://127.0.0.1:8766", SessionTTL: 7 * 24 * time.Hour, Enabled: true}), s, u, o
}

type testAuthStore interface {
	LoginRateLimiter
	beginlogin.Store
	completelogin.Store
	currentuser.Store
	logout.Store
}

type testAuthUsers interface {
	completelogin.Users
	currentuser.Users
}

type testAuthOAuth interface {
	beginlogin.OAuth
	completelogin.OAuth
}

func newServices(users testAuthUsers, store testAuthStore, oauth testAuthOAuth, tokens identity.TokenStore, ttl time.Duration) Services {
	return Services{
		AllowLogin:    store,
		BeginLogin:    beginlogin.New(store, oauth),
		CompleteLogin: completelogin.New(users, store, oauth, tokens, ttl),
		CurrentUser:   currentuser.New(users, store),
		Logout:        logout.New(store),
	}
}

func request(h http.Handler, method, path string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	for _, cookie := range cookies {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func begin(t *testing.T, h *Handler, returnTo string) (string, *http.Cookie) {
	t.Helper()
	w := request(h.Routes(), "GET", "/github?return_to="+url.QueryEscape(returnTo))
	if w.Code != 302 {
		t.Fatalf("start: %d %s", w.Code, w.Body.String())
	}
	u, err := url.Parse(w.Header().Get("Location"))
	if err != nil || u.Host != "github.com" {
		t.Fatalf("authorization URL: %s", w.Header().Get("Location"))
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("missing browser-binding cookie")
	}
	return u.Query().Get("state"), cookies[0]
}

func sessionCookie(t *testing.T, h *Handler, w *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range w.Result().Cookies() {
		if c.Name == h.sessionName && c.MaxAge > 0 {
			return c
		}
	}
	t.Fatal("session cookie not set")
	return nil
}

func TestLoginSessionAndLogout(t *testing.T) {
	h, store, users, oauth := testHandler()
	state, browser := begin(t, h, "/trending?period=weekly")
	flow := store.flows[state+browser.Value]
	startURL, _ := url.Parse(oauth.AuthorizationURL(state, "unused"))
	if !identity.ValidToken(state) || !identity.ValidToken(browser.Value) || !identity.ValidToken(flow.Verifier) || startURL.Query().Get("state") != state {
		t.Fatal("login secrets must use independent cryptographic random values")
	}
	if state == browser.Value || state == flow.Verifier {
		t.Fatal("secrets reused")
	}
	if !browser.HttpOnly || browser.Secure || browser.SameSite != http.SameSiteLaxMode || browser.MaxAge != 600 {
		t.Fatal("incorrect local flow cookie", browser)
	}
	oldToken := identity.RandomToken()
	store.sessions[oldToken] = identity.Session{UserID: users.user.ID, ExpiresAt: time.Now().Add(time.Hour)}
	w := request(h.Routes(), "GET", "/github/callback?code=test-code&state="+state, browser, &http.Cookie{Name: h.sessionName, Value: oldToken})
	if w.Code != 302 || w.Header().Get("Location") != h.options.AppBaseURL+"/trending?period=weekly" {
		t.Fatal("callback failed", w.Code, w.Header())
	}
	cookie := sessionCookie(t, h, w)
	if cookie.Value == oldToken || !cookie.HttpOnly || cookie.MaxAge != 604800 || cookie.Path != "/" {
		t.Fatal("invalid session cookie", cookie)
	}
	if _, ok := store.sessions[oldToken]; ok {
		t.Fatal("previous session retained")
	}
	if users.saves != 1 || oauth.calls != 1 || oauth.verifier != flow.Verifier {
		t.Fatal("OAuth exchange did not use stored verifier")
	}
	if len(store.flows) != 0 {
		t.Fatal("flow retained after callback")
	}
	w = request(h.Routes(), "GET", "/me", cookie)
	var body struct {
		User    *identity.User `json:"user"`
		Enabled bool           `json:"loginEnabled"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.User == nil || body.User.GitHubLogin != "octocat" || !body.Enabled {
		t.Fatal("me", w.Body.String(), err)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("private response must not be cached")
	}
	r := httptest.NewRequest("POST", "/logout", nil)
	r.Header.Set("Origin", h.options.AppBaseURL)
	r.AddCookie(cookie)
	w = httptest.NewRecorder()
	h.Routes().ServeHTTP(w, r)
	if w.Code != 204 || len(store.sessions) != 0 {
		t.Fatal("logout did not revoke session", w.Code)
	}
	w = request(h.Routes(), "GET", "/me", cookie)
	if !strings.Contains(w.Body.String(), `"user":null`) {
		t.Fatal("revoked cookie still authenticated")
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == h.sessionName && c.MaxAge != -1 {
			t.Fatal("stale cookie not cleared")
		}
	}
}

func TestCallbackSessionWriteFailurePreservesPreviousLogin(t *testing.T) {
	h, store, users, _ := testHandler()
	previous := identity.RandomToken()
	store.sessions[previous] = identity.Session{UserID: users.user.ID, ExpiresAt: time.Now().Add(time.Hour)}
	state, browser := begin(t, h, "/trending")
	store.sessionErr = errors.New("session write rejected")
	cookie := &http.Cookie{Name: h.sessionName, Value: previous}
	w := request(h.Routes(), "GET", "/github/callback?code=test-code&state="+state, browser, cookie)
	if w.Code != http.StatusFound || !strings.HasSuffix(w.Header().Get("Location"), "error=unavailable") {
		t.Fatal("failed replacement must report login failure", w.Code)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == h.sessionName {
			t.Fatal("failed replacement must preserve the browser's session cookie")
		}
	}
	if len(store.sessions) != 1 {
		t.Fatal("failed replacement lost the previous session or left a new one")
	}
	w = request(h.Routes(), "GET", "/me", cookie)
	var body AuthResponse
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.User == nil || body.User.ID != users.user.ID {
		t.Fatal("previous login must remain usable after failed replacement", err)
	}
}

func TestCallbackBrowserBindingAndReplay(t *testing.T) {
	h, store, users, oauth := testHandler()
	state, browser := begin(t, h, "/")
	path := "/github/callback?code=test-code&state=" + state
	wrong := &http.Cookie{Name: h.flowName, Value: identity.RandomToken()}
	for _, cookies := range [][]*http.Cookie{nil, {wrong}} {
		w := request(h.Routes(), "GET", path, cookies...)
		if !strings.HasSuffix(w.Header().Get("Location"), "error=expired") {
			t.Fatal("foreign callback accepted")
		}
	}
	if len(store.flows) != 1 || oauth.calls != 0 {
		t.Fatal("foreign browser consumed a flow")
	}
	request(h.Routes(), "GET", path, browser)
	w := request(h.Routes(), "GET", path, browser)
	if !strings.HasSuffix(w.Header().Get("Location"), "error=expired") || users.saves != 1 || oauth.calls != 1 {
		t.Fatal("replayed callback accepted")
	}
}

func TestCallbackFailuresDoNotCreateSessions(t *testing.T) {
	for _, mode := range []string{"denied", "missing-code", "github", "database", "redis"} {
		t.Run(mode, func(t *testing.T) {
			h, store, users, oauth := testHandler()
			state, browser := begin(t, h, "/")
			query := "?code=test-code&state=" + state
			switch mode {
			case "denied":
				query = "?error=access_denied&state=" + state
			case "missing-code":
				query = "?state=" + state
			case "github":
				oauth.fail = true
			case "database":
				users.fail = true
			case "redis":
				store.fail = true
			}
			w := request(h.Routes(), "GET", "/github/callback"+query, browser)
			if w.Code != 302 || !strings.Contains(w.Header().Get("Location"), "/login?error=") || len(store.sessions) != 0 {
				t.Fatal("failure authenticated user", w.Header())
			}
		})
	}
}

func TestExpiredSessionsAndStorageOutages(t *testing.T) {
	for _, mode := range []string{"missing", "expired", "deleted-user", "redis", "database"} {
		t.Run(mode, func(t *testing.T) {
			h, store, users, _ := testHandler()
			token := identity.RandomToken()
			store.sessions[token] = identity.Session{UserID: users.user.ID, ExpiresAt: time.Now().Add(time.Hour)}
			switch mode {
			case "missing":
				delete(store.sessions, token)
			case "expired":
				store.sessions[token] = identity.Session{ExpiresAt: time.Now().Add(-time.Hour)}
			case "deleted-user":
				users.missing = true
			case "redis":
				store.fail = true
			case "database":
				users.fail = true
			}
			w := request(h.Routes(), "GET", "/me", &http.Cookie{Name: h.sessionName, Value: token})
			if mode == "redis" || mode == "database" {
				if w.Code != 503 || len(w.Result().Cookies()) != 0 {
					t.Fatal("outage must not erase session", w.Code)
				}
			} else if w.Code != 200 || !strings.Contains(w.Body.String(), `"user":null`) {
				t.Fatal("stale session authenticated", w.Body.String())
			}
		})
	}
}

func TestLogoutRejectsCrossSiteAndPreservesFailedSession(t *testing.T) {
	for _, origin := range []string{"", "null", "https://evil.example", "http://127.0.0.1:8766.evil.example"} {
		h, _, _, _ := testHandler()
		r := httptest.NewRequest("POST", "/logout", nil)
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.Routes().ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatal("cross-site logout accepted", origin)
		}
	}
	h, store, _, _ := testHandler()
	store.fail = true
	r := httptest.NewRequest("POST", "/logout", nil)
	r.Header.Set("Origin", h.options.AppBaseURL)
	r.AddCookie(&http.Cookie{Name: h.sessionName, Value: identity.RandomToken()})
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, r)
	if w.Code != 503 || len(w.Result().Cookies()) != 0 {
		t.Fatal("logout failure must keep cookie for retry")
	}
}

func TestSecureCookiesAndDisabledLogin(t *testing.T) {
	_, store, users, oauth := testHandler()
	h := NewHandler(newServices(users, store, oauth, nil, time.Hour), Options{AppBaseURL: "https://gitdaily.example", SessionTTL: time.Hour, Enabled: true})
	_, cookie := begin(t, h, "/")
	if !cookie.Secure || !strings.HasPrefix(cookie.Name, "__Host-") || cookie.Domain != "" || cookie.Path != "/" {
		t.Fatal("HTTPS cookies must be host bound", cookie)
	}
	h.options.Enabled = false
	w := request(h.Routes(), "GET", "/github")
	if !strings.HasSuffix(w.Header().Get("Location"), "error=unavailable") {
		t.Fatal("disabled login offered OAuth")
	}
	w = request(h.Routes(), "GET", "/me")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"loginEnabled":false`) {
		t.Fatal("disabled status", w.Body.String())
	}
}

func TestPKCEChallenge(t *testing.T) {
	h, store, _, _ := testHandler()
	w := request(h.Routes(), "GET", "/github")
	u, _ := url.Parse(w.Header().Get("Location"))
	flow := store.flows[u.Query().Get("state")+w.Result().Cookies()[0].Value]
	sum := sha256.Sum256([]byte(flow.Verifier))
	if u.Query().Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Fatal("wrong PKCE challenge")
	}
}

func TestSafeReturnTo(t *testing.T) {
	for _, value := range []string{"", "https://evil.example", "//evil.example", "/\\evil.example", "/%5cevil.example", "/%2fevil.example", "/%0d%0aLocation:evil", "/api/auth/logout", "/login", "javascript:alert(1)", "////evil.example"} {
		if got := identity.SafeReturnTo(value); got != "/" {
			t.Errorf("unsafe return path %q => %q", value, got)
		}
	}
	if got := identity.SafeReturnTo("/trending?period=weekly"); got != "/trending?period=weekly" {
		t.Fatal("lost valid return path", got)
	}
}
