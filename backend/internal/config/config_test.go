package config

import "testing"

func TestAuthConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, app, callback, client, secret string
		valid                               bool
	}{
		{"local", "http://127.0.0.1:8766", "http://127.0.0.1:8766/api/auth/github/callback", "", "", true},
		{"production", "https://gitdaily.example", "https://gitdaily.example/api/auth/github/callback", "client", "secret", true},
		{"missing-secret", "https://gitdaily.example", "https://gitdaily.example/api/auth/github/callback", "client", "", false},
		{"http-production", "http://gitdaily.example", "http://gitdaily.example/api/auth/github/callback", "", "", false},
		{"path", "https://gitdaily.example/path", "https://gitdaily.example/api/auth/github/callback", "", "", false},
		{"credentials", "https://user:password@gitdaily.example", "https://gitdaily.example/api/auth/github/callback", "", "", false},
		{"wrong-origin", "https://gitdaily.example", "https://evil.example/api/auth/github/callback", "", "", false},
		{"wrong-path", "https://gitdaily.example", "https://gitdaily.example/wrong", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{AppBaseURL: tc.app, GitHubOAuthCallbackURL: tc.callback, GitHubOAuthClientID: tc.client, GitHubOAuthClientSecret: tc.secret}
			if err := cfg.validateAuth(); (err == nil) != tc.valid {
				t.Fatal("unexpected validation result", err)
			}
		})
	}
}
