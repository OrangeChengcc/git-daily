package upstream

import (
	"context"
	"encoding/json"
	"errors"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestGitHubOAuthExchange(t *testing.T) {
	var seenToken, seenUser bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			seenToken = true
			if r.Method != "POST" || r.ParseForm() != nil || r.Form.Get("code") != "one-time-code" || r.Form.Get("client_secret") != "secret" || r.Form.Get("code_verifier") != "verifier" || r.Form.Get("redirect_uri") != "http://127.0.0.1:8766/api/auth/github/callback" {
				t.Error("invalid token exchange")
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "private-access-token", "token_type": "bearer", "scope": "public_repo"})
		case "/user":
			seenUser = true
			if r.Header.Get("Authorization") != "Bearer private-access-token" {
				t.Error("missing bearer token")
			}
			_, _ = w.Write([]byte(`{"id":123,"login":"octocat","name":null,"avatar_url":"https://avatars.githubusercontent.com/u/123","email":"not-saved@example.com"}`))
		default:
			t.Error("unexpected request", r.URL.Path)
		}
	}))
	defer server.Close()
	g := testGitHubOAuth(t)
	g.tokenURL, g.userURL = server.URL+"/token", server.URL+"/user"
	profile, err := g.Authenticate(context.Background(), "one-time-code", "verifier")
	if err != nil || profile.ID != 123 || profile.Login != "octocat" || profile.Name != nil || !seenToken || !seenUser {
		t.Fatal("profile exchange", profile, err)
	}
	u, _ := url.Parse(g.AuthorizationURL("state", "challenge"))
	if u.Query().Get("scope") != "public_repo offline_access" || u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("code_challenge") != "challenge" || u.Query().Get("client_secret") != "" {
		t.Fatal("incorrect authorization parameters", u)
	}
}

func TestGitHubOAuthRejectsMissingPublicRepo(t *testing.T) {
	profileCalled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"access","token_type":"bearer","scope":"read:user"}`))
		case "/user":
			profileCalled = true
		}
	}))
	defer server.Close()
	g := testGitHubOAuth(t)
	g.tokenURL = server.URL + "/token"
	g.userURL = server.URL + "/user"
	_, _, err := g.AuthenticateWithToken(context.Background(), "code", "verifier")
	var authErr *application.OAuthFailure
	if !errors.As(err, &authErr) || authErr.Reason != "missing_public_repo" {
		t.Fatalf("error = %v", err)
	}
	if profileCalled {
		t.Fatal("profile request was made before required scope validation")
	}
}

func TestGitHubRejectsInvalidResponsesWithoutLeakingSecrets(t *testing.T) {
	for _, body := range []string{`{"error":"bad_verification_code","error_description":"secret"}`, `{"access_token":"secret","token_type":"mac"}`, `not json`, `{"access_token":"secret","token_type":"bearer"}`} {
		t.Run(body, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/user" {
					_, _ = w.Write([]byte(`{"id":0,"login":""}`))
					return
				}
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()
			g := testGitHubOAuth(t)
			g.tokenURL, g.userURL = server.URL+"/token", server.URL+"/user"
			_, err := g.Authenticate(context.Background(), "sensitive-code", "verifier")
			if err == nil || strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "sensitive-code") {
				t.Fatal("invalid response accepted or credentials leaked", err)
			}
		})
	}
	redirected := false
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected = true }))
	defer destination.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()
	g := testGitHubOAuth(t)
	g.tokenURL = source.URL
	if _, err := g.Authenticate(context.Background(), "code", "verifier"); err == nil || redirected {
		t.Fatal("token credentials forwarded through redirect")
	}
}

func TestGitHubOAuthRefreshesExpiringTokens(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" || r.Method != http.MethodPost || r.ParseForm() != nil ||
			r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "old-refresh" ||
			r.Form.Get("client_id") != "client" || r.Form.Get("client_secret") != "secret" {
			t.Error("invalid refresh request")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"new-access","refresh_token":"new-refresh","expires_in":28800,"refresh_token_expires_in":15897600,"scope":"public_repo","token_type":"bearer"}`))
	}))
	defer server.Close()
	g := testGitHubOAuth(t)
	g.tokenURL = server.URL + "/token"
	token, err := g.RefreshToken(context.Background(), "old-refresh")
	if err != nil || token.AccessToken != "new-access" || token.RefreshToken != "new-refresh" || len(token.Scopes) != 1 || token.Scopes[0] != "public_repo" {
		t.Fatalf("refresh result = %#v, err = %v", token, err)
	}
	if token.AccessTokenExpiresAt == nil || token.RefreshTokenExpiresAt == nil || time.Until(*token.AccessTokenExpiresAt) < 7*time.Hour {
		t.Fatalf("refresh expiry was not parsed: %#v", token)
	}
}

func TestRefreshReauthorizationDoesNotHideUpstreamOutage(t *testing.T) {
	for _, test := range []struct {
		body        string
		Status      int
		reauthorize bool
	}{
		{`{"error":"bad_refresh_token"}`, 200, true},
		{`{"error":"invalid_grant"}`, 200, true},
		{`{"error":"incorrect_client_credentials"}`, 200, false},
		{`{}`, 503, false},
		{`not-json`, 200, false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(test.Status)
			_, _ = w.Write([]byte(test.body))
		}))
		g := testGitHubOAuth(t)
		g.tokenURL = server.URL
		_, err := g.RefreshToken(context.Background(), "expired-refresh")
		server.Close()
		if err == nil || errors.Is(err, application.ErrGitHubReauthorizationRequired) != test.reauthorize {
			t.Fatalf("status=%d body=%s err=%v", test.Status, test.body, err)
		}
	}
}

func testGitHubOAuth(t *testing.T) *GitHubOAuth {
	t.Helper()
	g, err := NewGitHubOAuth("client", "secret", "http://127.0.0.1:8766/api/auth/github/callback", "")
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestGitHubOAuthUsesExplicitProxyForBothRequests(t *testing.T) {
	var paths []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Host+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			if r.ParseForm() != nil || r.Form.Get("client_secret") != "secret" || r.Form.Get("code_verifier") != "verifier" {
				t.Error("proxy did not receive complete token exchange")
			}
			_, _ = w.Write([]byte(`{"access_token":"private-token","token_type":"bearer","scope":"public_repo"}`))
		case "/user":
			if r.Header.Get("Authorization") != "Bearer private-token" {
				t.Error("profile request missing token")
			}
			_, _ = w.Write([]byte(`{"id":123,"login":"octocat"}`))
		default:
			t.Error("unexpected proxy path", r.URL.Path)
		}
	}))
	defer proxy.Close()
	g, err := NewGitHubOAuth("client", "secret", "http://127.0.0.1:8766/api/auth/github/callback", proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	g.tokenURL, g.userURL = "http://oauth.invalid/token", "http://api.invalid/user"
	profile, err := g.Authenticate(context.Background(), "code", "verifier")
	if err != nil || profile.ID != 123 || strings.Join(paths, ",") != "oauth.invalid/token,api.invalid/user" {
		t.Fatal("OAuth requests did not use configured proxy", paths, err)
	}
	for _, value := range []string{"file:///sensitive-secret", "https://", "://sensitive-secret"} {
		if _, err := NewGitHubOAuth("client", "secret", "http://127.0.0.1:8766/api/auth/github/callback", value); err == nil || strings.Contains(err.Error(), "sensitive-secret") {
			t.Fatal("invalid proxy accepted or credentials leaked", err)
		}
	}
}

type failingOAuthTransport struct{ err error }

func (f failingOAuthTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, f.err
}

func TestGitHubOAuthFailureDiagnosticsAreRedacted(t *testing.T) {
	for _, reason := range []string{"timeout", "network_error"} {
		t.Run(reason, func(t *testing.T) {
			g := testGitHubOAuth(t)
			cause := errors.New("sensitive-token-and-code")
			if reason == "timeout" {
				cause = &url.Error{Op: "POST", URL: "https://sensitive-token-and-code.invalid", Err: context.DeadlineExceeded}
			}
			g.Client.Transport = failingOAuthTransport{cause}
			_, err := g.Authenticate(context.Background(), "sensitive-code", "sensitive-verifier")
			var failure *application.OAuthFailure
			if !errors.As(err, &failure) || failure.Stage != "token_exchange" || failure.Reason != reason || strings.Contains(err.Error(), "sensitive") {
				t.Fatal("unsafe or incomplete diagnostic", err)
			}
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"error":"incorrect_client_credentials","error_description":"sensitive-secret"}`))
	}))
	defer server.Close()
	g := testGitHubOAuth(t)
	g.tokenURL = server.URL
	_, err := g.Authenticate(context.Background(), "sensitive-code", "verifier")
	var failure *application.OAuthFailure
	if !errors.As(err, &failure) || failure.Reason != "incorrect_client_credentials" || strings.Contains(err.Error(), "sensitive") {
		t.Fatal("credential failure diagnostic leaked data or lost reason", err)
	}
}
