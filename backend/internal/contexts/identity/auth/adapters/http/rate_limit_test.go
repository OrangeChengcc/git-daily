package http

import (
	"errors"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestLoginLimitPreservesFlowAndAllowsRetry(t *testing.T) {
	h, store, users, oauth := testHandler()
	state, browser := begin(t, h, "/trending")
	store.limitRetry = 1500 * time.Millisecond
	callback := "/github/callback?code=test-code&state=" + state
	for _, path := range []string{"/github", callback} {
		w := request(h.Routes(), "GET", path, browser)
		if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "2" ||
			w.Header().Get("Cache-Control") != "no-store" || len(w.Result().Cookies()) != 0 ||
			!strings.Contains(w.Body.String(), "登录请求过于频繁") {
			t.Fatalf("incorrect rate limit response: %d %v %s", w.Code, w.Header(), w.Body.String())
		}
	}
	if len(store.flows) != 1 || len(store.sessions) != 0 || users.saves != 0 || oauth.calls != 0 {
		t.Fatal("limited requests changed authentication state or contacted GitHub")
	}
	store.limitRetry = 0
	w := request(h.Routes(), "GET", callback, browser)
	if w.Code != 302 || !strings.HasSuffix(w.Header().Get("Location"), "/trending") || oauth.calls != 1 {
		t.Fatal("callback could not resume after the limit expired", w.Code, w.Header())
	}
	sessionCookie(t, h, w)
}

func TestLoginLimiterOutageFailsClosedWithoutBlockingLogout(t *testing.T) {
	h, store, users, oauth := testHandler()
	state, browser := begin(t, h, "/")
	store.limitErr = errors.New("sensitive internal error")
	for _, path := range []string{"/github", "/github/callback?code=test-code&state=" + state} {
		w := request(h.Routes(), "GET", path, browser)
		if w.Code != 503 || w.Header().Get("Retry-After") != "5" || len(w.Result().Cookies()) != 0 ||
			strings.Contains(w.Body.String(), "sensitive") {
			t.Fatal("limiter failure must fail closed without disclosing internal errors", w.Code, w.Header())
		}
	}
	if oauth.calls != 0 || len(store.flows) != 1 {
		t.Fatal("limiter failure consumed flow or contacted GitHub")
	}
	// The login budget must not prevent checking or revoking an existing session.
	store.limitRetry = time.Minute
	token := application.RandomToken()
	store.sessions[token] = application.Session{UserID: users.user.ID, ExpiresAt: time.Now().Add(time.Hour)}
	cookie := &http.Cookie{Name: h.sessionName, Value: token}
	if w := request(h.Routes(), "GET", "/me", cookie); w.Code != 200 {
		t.Fatal("login limiter blocked session lookup", w.Code)
	}
	r := httptest.NewRequest("POST", "/logout", nil)
	r.Header.Set("Origin", h.options.AppBaseURL)
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	h.Routes().ServeHTTP(w, r)
	if w.Code != 204 || len(store.sessions) != 0 {
		t.Fatal("login limiter blocked logout", w.Code)
	}
}

func TestLoginIdentityTrustBoundary(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("10.0.0.0/24")}
	for _, tc := range []struct {
		name, remote, forwarded, want string
		trust                         bool
	}{
		{"direct", "198.51.100.2:123", "", "198.51.100.2", false},
		{"spoofed-header", "198.51.100.2:456", "203.0.113.9", "198.51.100.2", false},
		{"untrusted-next", "127.0.0.1:456", "203.0.113.9", "127.0.0.1", false},
		{"trusted-edge", "127.0.0.1:456", "203.0.113.9", "203.0.113.9", true},
		{"skip-trusted-hops", "127.0.0.1:456", "203.0.113.9, 10.0.0.2", "203.0.113.9", true},
		{"ignore-forged-leftmost", "127.0.0.1:456", "192.0.2.99, 203.0.113.9, 10.0.0.2", "203.0.113.9", true},
		{"invalid-chain", "127.0.0.1:456", "garbage, 203.0.113.9", "127.0.0.1", true},
		{"empty-chain", "127.0.0.1:456", "", "127.0.0.1", true},
		{"excessive-chain", "127.0.0.1:456", strings.Repeat("192.0.2.1,", 33) + "203.0.113.9", "127.0.0.1", true},
		{"ipv4-mapped-peer", "[::ffff:198.51.100.2]:456", "", "198.51.100.2", false},
		{"ipv4-mapped-forwarded", "127.0.0.1:456", "::ffff:203.0.113.9", "203.0.113.9", true},
		{"ipv6-network", "[2001:db8:1:2::abcd]:456", "", "2001:db8:1:2::/64", false},
		{"ipv6-address-rotation", "[2001:db8:1:2::ffff]:456", "", "2001:db8:1:2::/64", false},
		{"invalid-peer", "invalid", "203.0.113.9", "unknown", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _, _, _ := testHandler()
			if tc.trust {
				h.options.TrustedProxies = trusted
			}
			r := httptest.NewRequest("GET", "/github", nil)
			r.RemoteAddr = tc.remote
			r.Header.Set("X-Forwarded-For", tc.forwarded)
			r.Header.Set("X-Real-IP", "192.0.2.88")
			r.Header.Set("Forwarded", "for=192.0.2.77")
			if got := h.loginIdentity(r); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
	h, _, _, _ := testHandler()
	h.options.TrustedProxies = trusted
	r := httptest.NewRequest("GET", "/github", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Add("X-Forwarded-For", "192.0.2.99")
	r.Header.Add("X-Forwarded-For", "203.0.113.9")
	if got := h.loginIdentity(r); got != "203.0.113.9" {
		t.Fatal("multiple header values changed proxy order", got)
	}
}
