package config

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr                 string
	DatabaseURL              string
	RedisAddr                string
	RedisPassword            string
	GitHubToken              string
	GitHubAPIURL             string
	GitHubWebProxy           string
	SyncInterval             time.Duration
	CacheTTL                 time.Duration
	AIAPIURL                 string
	AIAPIKey                 string
	AIModel                  string
	GitHubOAuthClientID      string
	GitHubOAuthClientSecret  string
	GitHubOAuthCallbackURL   string
	GitHubOAuthProxy         string
	AppBaseURL               string
	AuthSessionTTL           time.Duration
	AuthTrustedProxies       []netip.Prefix
	GitHubTokenEncryptionKey []byte
}

func Load() (Config, error) {
	// Existing process environment takes precedence over the local file.
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return Config{}, fmt.Errorf("read .env: %w", err)
	}
	cfg := Config{
		HTTPAddr:                value("HTTP_ADDR", "127.0.0.1:8080"),
		DatabaseURL:             value("DATABASE_URL", "postgres://gitdaily:gitdaily_dev@127.0.0.1:5432/gitdaily?sslmode=disable"),
		RedisAddr:               value("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:           os.Getenv("REDIS_PASSWORD"),
		GitHubToken:             strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		GitHubAPIURL:            value("GITHUB_API_URL", "https://api.github.com"),
		GitHubWebProxy:          strings.TrimSpace(os.Getenv("GITHUB_WEB_PROXY")),
		GitHubOAuthClientID:     firstNonEmptyEnv("GITHUB_APP_CLIENT_ID", "GITHUB_OAUTH_CLIENT_ID"),
		GitHubOAuthClientSecret: firstNonEmptyEnv("GITHUB_APP_CLIENT_SECRET", "GITHUB_OAUTH_CLIENT_SECRET"),
		GitHubOAuthProxy:        strings.TrimSpace(os.Getenv("GITHUB_OAUTH_PROXY")),
		AIAPIURL:                value("AI_API_URL", "https://api.openai.com/v1"),
		AIAPIKey:                strings.TrimSpace(os.Getenv("AI_API_KEY")),
		AIModel:                 value("AI_MODEL", "gpt-4o-mini"),
		AppBaseURL:              strings.TrimRight(value("APP_BASE_URL", "http://127.0.0.1:8766"), "/"),
	}
	cfg.GitHubOAuthCallbackURL = value("GITHUB_OAUTH_CALLBACK_URL", cfg.AppBaseURL+"/api/auth/github/callback")
	if err := cfg.validateAuth(); err != nil {
		return Config{}, err
	}
	keyValue := strings.TrimSpace(os.Getenv("GITHUB_TOKEN_ENCRYPTION_KEY"))
	if keyValue != "" {
		key, decodeErr := base64.StdEncoding.DecodeString(keyValue)
		if decodeErr != nil || len(key) != 32 {
			return Config{}, fmt.Errorf("GITHUB_TOKEN_ENCRYPTION_KEY must be base64 for exactly 32 bytes")
		}
		cfg.GitHubTokenEncryptionKey = key
	}
	var err error
	cfg.AuthTrustedProxies, err = parseTrustedProxies(os.Getenv("AUTH_TRUSTED_PROXY_CIDRS"))
	if err != nil {
		return Config{}, err
	}
	cfg.AuthSessionTTL, err = duration("AUTH_SESSION_TTL", "168h")
	if err != nil || cfg.AuthSessionTTL < time.Minute || cfg.AuthSessionTTL > 30*24*time.Hour {
		return Config{}, fmt.Errorf("AUTH_SESSION_TTL must be between 1m and 720h")
	}
	if _, _, err := net.SplitHostPort(cfg.HTTPAddr); err != nil {
		return Config{}, fmt.Errorf("HTTP_ADDR must be host:port")
	}
	if cfg.GitHubWebProxy != "" {
		proxy, err := url.Parse(cfg.GitHubWebProxy)
		if err != nil || proxy.Host == "" || (proxy.Scheme != "http" && proxy.Scheme != "https" && proxy.Scheme != "socks5") {
			return Config{}, fmt.Errorf("GITHUB_WEB_PROXY must be an HTTP(S) or SOCKS5 proxy URL")
		}
	}
	if _, _, err := net.SplitHostPort(cfg.RedisAddr); err != nil {
		return Config{}, fmt.Errorf("REDIS_ADDR must be host:port")
	}
	u, err := url.Parse(cfg.GitHubAPIURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return Config{}, fmt.Errorf("GITHUB_API_URL must be an HTTP(S) URL without credentials")
	}
	cfg.SyncInterval, err = duration("SYNC_INTERVAL", "1h")
	if err != nil {
		return Config{}, err
	}
	cfg.CacheTTL, err = duration("CACHE_TTL", "1m")
	if err != nil {
		return Config{}, err
	}
	if cfg.GitHubToken == "" && os.Getenv("GITHUB_TOKEN_FILE") != "" {
		content, err := os.ReadFile(os.Getenv("GITHUB_TOKEN_FILE"))
		if err != nil {
			return Config{}, fmt.Errorf("cannot read GITHUB_TOKEN_FILE")
		}
		token := regexp.MustCompile(`(?:github_pat_[A-Za-z0-9_]+|gh[pousr]_[A-Za-z0-9_]+)`).Find(content)
		if token != nil {
			cfg.GitHubToken = string(token)
		} else {
			cfg.GitHubToken = strings.TrimSpace(string(content))
		}
	}
	if cfg.AIAPIKey != "" {
		aiURL, err := url.Parse(cfg.AIAPIURL)
		if err != nil || aiURL.Host == "" || (aiURL.Scheme != "https" && aiURL.Scheme != "http") || aiURL.User != nil {
			return Config{}, fmt.Errorf("AI_API_URL must be an HTTP(S) URL without credentials")
		}
		if cfg.AIModel == "" {
			return Config{}, fmt.Errorf("AI_MODEL must not be empty when AI_API_KEY is configured")
		}
	}
	return cfg, nil
}

func value(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func firstNonEmptyEnv(keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

func duration(key, fallback string) (time.Duration, error) {
	d, err := time.ParseDuration(value(key, fallback))
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration", key)
	}
	return d, nil
}

func (c Config) validateAuth() error {
	if c.GitHubOAuthProxy != "" {
		proxy, err := url.Parse(c.GitHubOAuthProxy)
		if err != nil || proxy.Host == "" || (proxy.Scheme != "http" && proxy.Scheme != "https" && proxy.Scheme != "socks5") {
			return fmt.Errorf("GITHUB_OAUTH_PROXY must be an HTTP(S) or SOCKS5 proxy URL")
		}
	}
	if (c.GitHubOAuthClientID == "") != (c.GitHubOAuthClientSecret == "") {
		return fmt.Errorf("configure both GITHUB_OAUTH_CLIENT_ID and GITHUB_OAUTH_CLIENT_SECRET")
	}
	app, err := url.Parse(c.AppBaseURL)
	if err != nil || app.Hostname() == "" || app.User != nil || app.Path != "" || app.RawQuery != "" || app.Fragment != "" || app.ForceQuery {
		return fmt.Errorf("APP_BASE_URL must be an origin without a path, credentials, query or fragment")
	}
	if app.Scheme != "https" && !(app.Scheme == "http" && (app.Hostname() == "localhost" || app.Hostname() == "127.0.0.1" || app.Hostname() == "::1")) {
		return fmt.Errorf("APP_BASE_URL must use HTTPS except for localhost development")
	}
	callback, err := url.Parse(c.GitHubOAuthCallbackURL)
	if err != nil || callback.User != nil || callback.Scheme != app.Scheme || callback.Host != app.Host ||
		callback.Path != "/api/auth/github/callback" || callback.RawPath != "" || callback.RawQuery != "" || callback.Fragment != "" || callback.ForceQuery {
		return fmt.Errorf("GITHUB_OAUTH_CALLBACK_URL must equal APP_BASE_URL + /api/auth/github/callback")
	}
	return nil
}

func parseTrustedProxies(value string) ([]netip.Prefix, error) {
	if strings.TrimSpace(value) == "" {
		return nil, nil
	}
	var proxies []netip.Prefix
	for _, entry := range strings.Split(value, ",") {
		prefix, err := netip.ParsePrefix(strings.TrimSpace(entry))
		if err != nil || prefix.Addr().Is4In6() || prefix.Bits() == 0 {
			return nil, fmt.Errorf("AUTH_TRUSTED_PROXY_CIDRS must contain specific IPv4/IPv6 proxy CIDRs, not all addresses")
		}
		proxies = append(proxies, prefix.Masked())
	}
	return proxies, nil
}
