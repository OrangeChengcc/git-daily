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

func TestTrustedProxyConfiguration(t *testing.T) {
	for _, tc := range []struct {
		value string
		count int
		valid bool
	}{
		{"", 0, true},
		{"  ", 0, true},
		{"127.0.0.1/32, ::1/128", 2, true},
		{"10.0.0.2/24", 1, true},
		{"127.0.0.1", 0, false},
		{"127.0.0.1/32,", 0, false},
		{"0.0.0.0/0", 0, false},
		{"::/0", 0, false},
		{"::ffff:127.0.0.1/128", 0, false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			got, err := parseTrustedProxies(tc.value)
			if (err == nil) != tc.valid || tc.valid && len(got) != tc.count {
				t.Fatal("unexpected proxy configuration", got, err)
			}
		})
	}
}

func TestOAuthProxyConfiguration(t *testing.T) {
	for _, tc := range []struct {
		proxy string
		valid bool
	}{
		{"", true}, {"http://127.0.0.1:7890", true}, {"https://proxy.example:8443", true},
		{"socks5://127.0.0.1:7890", true}, {"file:///private", false}, {"https://", false},
	} {
		cfg := Config{AppBaseURL: "http://127.0.0.1:8766", GitHubOAuthCallbackURL: "http://127.0.0.1:8766/api/auth/github/callback", GitHubOAuthProxy: tc.proxy}
		if err := cfg.validateAuth(); (err == nil) != tc.valid {
			t.Error("unexpected proxy validation result", tc.proxy, err)
		}
	}
}
