package config

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	VisitSigningKey          []byte
	EmbeddingAPIURL          string
	EmbeddingAPIKey          string
	EmbeddingModel           string
	DescriptionAPIURL        string
	DescriptionAPIKey        string
	DescriptionModel         string
	DescriptionPollInterval  time.Duration
	DescriptionBatchSize     int32
	HTTPAddr                 string
	DatabaseURL              string
	RedisAddr                string
	RedisPassword            string
	GitHubToken              string
	GitHubAPIURL             string
	GitHubWebProxy           string
	SyncInterval             time.Duration
	ProjectPollInterval      time.Duration
	ProjectCheckInterval     time.Duration
	ProjectBatchSize         int32
	ReadmePollInterval       time.Duration
	ReadmeCheckInterval      time.Duration
	ReadmeBatchSize          int32
	CacheTTL                 time.Duration
	DailyStartDate           string
	DailyCount               int
	DailyCacheTTL            time.Duration
	DailyNegativeCacheTTL    time.Duration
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
		EmbeddingAPIURL:   strings.TrimRight(value("EMBEDDING_API_URL", "https://api.siliconflow.cn/v1"), "/"),
		EmbeddingAPIKey:   strings.TrimSpace(os.Getenv("EMBEDDING_API_KEY")),
		EmbeddingModel:    value("EMBEDDING_MODEL", "Qwen/Qwen3-Embedding-4B"),
		DescriptionAPIURL: strings.TrimRight(value("DESCRIPTION_API_URL", "https://api.deepseek.com/chat/completions"), "/"),
		DescriptionAPIKey: strings.TrimSpace(os.Getenv("DESCRIPTION_API_KEY")),
		DescriptionModel:  value("DESCRIPTION_MODEL", "deepseek-flash"),
		HTTPAddr:          value("HTTP_ADDR", "127.0.0.1:8080"),
		DatabaseURL:       value("DATABASE_URL", "postgres://gitdaily:gitdaily_dev@127.0.0.1:5432/gitdaily?sslmode=disable"),
		RedisAddr:         value("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:     os.Getenv("REDIS_PASSWORD"),
		GitHubToken:       strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		GitHubAPIURL:      value("GITHUB_API_URL", "https://api.github.com"),
		GitHubWebProxy:    strings.TrimSpace(os.Getenv("GITHUB_WEB_PROXY")),
		// OAuth App credentials are intentionally separate from any GitHub App
		// credentials. Star write support requires the OAuth public_repo scope.
		GitHubOAuthClientID:     strings.TrimSpace(os.Getenv("GITHUB_OAUTH_CLIENT_ID")),
		GitHubOAuthClientSecret: strings.TrimSpace(os.Getenv("GITHUB_OAUTH_CLIENT_SECRET")),
		GitHubOAuthProxy:        strings.TrimSpace(os.Getenv("GITHUB_OAUTH_PROXY")),
		AppBaseURL:              strings.TrimRight(value("APP_BASE_URL", "http://127.0.0.1:8766"), "/"),
		DailyStartDate:          value("DAILY_START_DATE", "2026-11-06"),
	}
	embeddingURL, embeddingErr := url.Parse(cfg.EmbeddingAPIURL)
	if embeddingErr != nil || embeddingURL.Host == "" || embeddingURL.User != nil || embeddingURL.RawQuery != "" || embeddingURL.Fragment != "" || (embeddingURL.Scheme != "https" && embeddingURL.Scheme != "http") {
		return Config{}, fmt.Errorf("EMBEDDING_API_URL must be an HTTP(S) URL without credentials, query or fragment")
	}
	if cfg.EmbeddingModel != "Qwen/Qwen3-Embedding-4B" {
		return Config{}, fmt.Errorf("EMBEDDING_MODEL must be Qwen/Qwen3-Embedding-4B for the current 1024-dimensional index")
	}
	descriptionURL, descriptionErr := url.Parse(cfg.DescriptionAPIURL)
	if descriptionErr != nil || descriptionURL.Host == "" || descriptionURL.User != nil || descriptionURL.RawQuery != "" || descriptionURL.Fragment != "" || (descriptionURL.Scheme != "https" && descriptionURL.Scheme != "http") {
		return Config{}, fmt.Errorf("DESCRIPTION_API_URL must be an HTTP(S) URL without credentials, query or fragment")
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
	visitKey := strings.TrimSpace(os.Getenv("VISIT_SIGNING_KEY"))
	if visitKey != "" {
		key, err := base64.StdEncoding.DecodeString(visitKey)
		if err != nil || len(key) != 32 {
			return Config{}, fmt.Errorf("VISIT_SIGNING_KEY must be base64 for exactly 32 bytes")
		}
		cfg.VisitSigningKey = key
	} else if strings.HasPrefix(cfg.AppBaseURL, "https://") {
		return Config{}, fmt.Errorf("VISIT_SIGNING_KEY is required for HTTPS deployments")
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
	startDate, dateErr := time.Parse("2006-01-02", cfg.DailyStartDate)
	if dateErr != nil || startDate.Format("2006-01-02") != cfg.DailyStartDate || cfg.DailyStartDate < "0001-01-01" {
		return Config{}, fmt.Errorf("DAILY_START_DATE must be a valid YYYY-MM-DD date")
	}
	cfg.DailyCount, err = strconv.Atoi(value("DAILY_COUNT", "10"))
	if err != nil || cfg.DailyCount < 1 || cfg.DailyCount > 100 {
		return Config{}, fmt.Errorf("DAILY_COUNT must be between 1 and 100")
	}
	cfg.DailyCacheTTL, err = duration("DAILY_CACHE_TTL", "1m")
	if err != nil {
		return Config{}, err
	}
	cfg.DailyNegativeCacheTTL, err = duration("DAILY_NEGATIVE_CACHE_TTL", "30s")
	if err != nil {
		return Config{}, err
	}
	cfg.ProjectPollInterval, err = duration("PROJECT_POLL_INTERVAL", "15m")
	if err != nil {
		return Config{}, err
	}
	cfg.ProjectCheckInterval, err = duration("PROJECT_CHECK_INTERVAL", "24h")
	if err != nil {
		return Config{}, err
	}
	projectBatchSize, err := strconv.Atoi(value("PROJECT_BATCH_SIZE", "50"))
	if err != nil || projectBatchSize < 1 || projectBatchSize > 500 {
		return Config{}, fmt.Errorf("PROJECT_BATCH_SIZE must be between 1 and 500")
	}
	cfg.ProjectBatchSize = int32(projectBatchSize)
	cfg.ReadmePollInterval, err = duration("README_POLL_INTERVAL", "1h")
	if err != nil {
		return Config{}, err
	}
	cfg.ReadmeCheckInterval, err = duration("README_CHECK_INTERVAL", "168h")
	if err != nil {
		return Config{}, err
	}
	batchSize, err := strconv.Atoi(value("README_BATCH_SIZE", "50"))
	if err != nil || batchSize < 1 || batchSize > 500 {
		return Config{}, fmt.Errorf("README_BATCH_SIZE must be between 1 and 500")
	}
	cfg.ReadmeBatchSize = int32(batchSize)
	cfg.DescriptionPollInterval, err = duration("DESCRIPTION_POLL_INTERVAL", "5m")
	if err != nil {
		return Config{}, err
	}
	descriptionBatchSize, err := strconv.Atoi(value("DESCRIPTION_BATCH_SIZE", "30"))
	if err != nil || descriptionBatchSize < 1 || descriptionBatchSize > 100 {
		return Config{}, fmt.Errorf("DESCRIPTION_BATCH_SIZE must be between 1 and 100")
	}
	cfg.DescriptionBatchSize = int32(descriptionBatchSize)
	return cfg, nil
}

func value(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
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
