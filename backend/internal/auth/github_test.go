package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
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
			_ = json.NewEncoder(w).Encode(map[string]string{"access_token": "private-access-token", "token_type": "bearer"})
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
	g := NewGitHubOAuth("client", "secret", "http://127.0.0.1:8766/api/auth/github/callback")
	g.tokenURL, g.userURL = server.URL+"/token", server.URL+"/user"
	profile, err := g.Authenticate(context.Background(), "one-time-code", "verifier")
	if err != nil || profile.ID != 123 || profile.Login != "octocat" || profile.Name != nil || !seenToken || !seenUser {
		t.Fatal("profile exchange", profile, err)
	}
	u, _ := url.Parse(g.AuthorizationURL("state", "challenge"))
	if u.Query().Get("scope") != "" || u.Query().Get("code_challenge_method") != "S256" || u.Query().Get("code_challenge") != "challenge" || u.Query().Get("client_secret") != "" {
		t.Fatal("incorrect authorization parameters", u)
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
			g := NewGitHubOAuth("client", "secret", "https://gitdaily.example/api/auth/github/callback")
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
	g := NewGitHubOAuth("client", "secret", "https://gitdaily.example/api/auth/github/callback")
	g.tokenURL = source.URL
	if _, err := g.Authenticate(context.Background(), "code", "verifier"); err == nil || redirected {
		t.Fatal("token credentials forwarded through redirect")
	}
}
