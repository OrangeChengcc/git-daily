package config

import (
	"strings"
	"testing"
	"time"
)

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

func TestReadmeScheduleConfiguration(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		valid      bool
	}{
		{"README_POLL_INTERVAL", "0s", false}, {"README_POLL_INTERVAL", "-1h", false},
		{"README_CHECK_INTERVAL", "seven days", false}, {"README_CHECK_INTERVAL", "0h", false},
		{"README_BATCH_SIZE", "0", false}, {"README_BATCH_SIZE", "501", false}, {"README_BATCH_SIZE", "abc", false},
		{"README_BATCH_SIZE", "50", true},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv("README_POLL_INTERVAL", "1h")
			t.Setenv("README_CHECK_INTERVAL", "168h")
			t.Setenv("README_BATCH_SIZE", "50")
			t.Setenv(tc.key, tc.value)
			cfg, err := Load()
			if tc.valid {
				if err != nil || cfg.ReadmePollInterval != time.Hour || cfg.ReadmeCheckInterval != 168*time.Hour || cfg.ReadmeBatchSize != 50 {
					t.Fatal("unexpected README configuration", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatal("expected README configuration validation", tc.key, err)
			}
		})
	}
}

func TestProjectScheduleConfiguration(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		valid      bool
	}{
		{"PROJECT_POLL_INTERVAL", "0m", false}, {"PROJECT_CHECK_INTERVAL", "-24h", false},
		{"PROJECT_BATCH_SIZE", "0", false}, {"PROJECT_BATCH_SIZE", "501", false}, {"PROJECT_BATCH_SIZE", "bad", false},
		{"PROJECT_BATCH_SIZE", "50", true},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv("PROJECT_POLL_INTERVAL", "15m")
			t.Setenv("PROJECT_CHECK_INTERVAL", "24h")
			t.Setenv("PROJECT_BATCH_SIZE", "50")
			t.Setenv(tc.key, tc.value)
			cfg, err := Load()
			if tc.valid {
				if err != nil || cfg.ProjectPollInterval != 15*time.Minute || cfg.ProjectCheckInterval != 24*time.Hour || cfg.ProjectBatchSize != 50 {
					t.Fatal("unexpected project configuration", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Fatal("expected configuration validation", tc.key, err)
			}
		})
	}
}

func TestEmbeddingConfiguration(t *testing.T) {
	for _, tc := range []struct {
		endpoint, model string
		valid           bool
	}{
		{"https://api.siliconflow.cn/v1", "Qwen/Qwen3-Embedding-4B", true},
		{"https://user:private@api.example/v1", "Qwen/Qwen3-Embedding-4B", false},
		{"https://api.example/v1?key=private", "Qwen/Qwen3-Embedding-4B", false},
		{"file:///private", "Qwen/Qwen3-Embedding-4B", false},
		{"https://api.siliconflow.cn/v1", "different-vector-space", false},
	} {
		t.Run(tc.endpoint+tc.model, func(t *testing.T) {
			t.Setenv("EMBEDDING_API_URL", tc.endpoint)
			t.Setenv("EMBEDDING_MODEL", tc.model)
			_, err := Load()
			if (err == nil) != tc.valid {
				t.Fatal("unexpected embedding config validation", err)
			}
			if err != nil && strings.Contains(err.Error(), "private") {
				t.Fatal("credentials leaked in config error")
			}
		})
	}
}
