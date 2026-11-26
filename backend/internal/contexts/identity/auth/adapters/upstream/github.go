package upstream

import (
	"context"
	"encoding/json"
	"errors"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type GitHubOAuth struct {
	clientID     string
	clientSecret string
	callbackURL  string
	authorizeURL string
	tokenURL     string
	userURL      string
	Client       *http.Client
}

func NewGitHubOAuth(clientID, clientSecret, callbackURL, proxyURL string) (*GitHubOAuth, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if proxyURL != "" {
		proxy, err := url.Parse(proxyURL)
		if err != nil || proxy.Host == "" || (proxy.Scheme != "http" && proxy.Scheme != "https" && proxy.Scheme != "socks5") {
			return nil, errors.New("GITHUB_OAUTH_PROXY must be an HTTP(S) or SOCKS5 proxy URL")
		}
		transport.Proxy = http.ProxyURL(proxy)
	}
	return &GitHubOAuth{
		clientID: clientID, clientSecret: clientSecret, callbackURL: callbackURL,
		authorizeURL: "https://github.com/login/oauth/authorize",
		tokenURL:     "https://github.com/login/oauth/access_token", userURL: "https://api.github.com/user",
		Client: &http.Client{Transport: transport, Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func (g *GitHubOAuth) AuthorizationURL(state, challenge string) string {
	values := url.Values{
		"client_id": {g.clientID}, "redirect_uri": {g.callbackURL}, "state": {state},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"},
		// public_repo is required by GitHub for adding or removing Stars on
		// public repositories. offline_access opts this OAuth App into short-
		// lived access tokens and refresh-token rotation.
		"scope": {"public_repo offline_access"},
	}
	return g.authorizeURL + "?" + values.Encode()
}

func (g *GitHubOAuth) Authenticate(ctx context.Context, code, verifier string) (application.Profile, error) {
	profile, _, err := g.AuthenticateWithToken(ctx, code, verifier)
	return profile, err
}

func (g *GitHubOAuth) RefreshToken(ctx context.Context, refreshToken string) (application.GitHubToken, error) {
	values := url.Values{"client_id": {g.clientID}, "client_secret": {g.clientSecret}, "grant_type": {"refresh_token"}, "refresh_token": {refreshToken}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.tokenURL, strings.NewReader(values.Encode()))
	if err != nil {
		return application.GitHubToken{}, &application.OAuthFailure{Stage: "token_refresh", Reason: "invalid_request", Status: 0}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token githubTokenPayload
	if err := g.request(req, &token, "token_refresh"); err != nil {
		return application.GitHubToken{}, err
	}
	if token.Error == "bad_refresh_token" || token.Error == "expired_token" || token.Error == "invalid_grant" {
		return application.GitHubToken{}, errors.Join(application.ErrGitHubReauthorizationRequired, &application.OAuthFailure{Stage: "token_refresh", Reason: "token_rejected", Status: http.StatusOK})
	}
	if token.Error != "" || token.AccessToken == "" || !strings.EqualFold(token.TokenType, "bearer") {
		return application.GitHubToken{}, &application.OAuthFailure{Stage: "token_refresh", Reason: "token_rejected", Status: http.StatusOK}
	}
	return tokenSet(token), nil
}

func (g *GitHubOAuth) AuthenticateWithToken(ctx context.Context, code, verifier string) (application.Profile, application.GitHubToken, error) {
	values := url.Values{
		"client_id": {g.clientID}, "client_secret": {g.clientSecret}, "code": {code},
		"redirect_uri": {g.callbackURL}, "code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.tokenURL, strings.NewReader(values.Encode()))
	if err != nil {
		return application.Profile{}, application.GitHubToken{}, &application.OAuthFailure{Stage: "token_exchange", Reason: "invalid_request", Status: 0}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token githubTokenPayload
	if err := g.request(req, &token, "token_exchange"); err != nil {
		return application.Profile{}, application.GitHubToken{}, err
	}
	if token.Error != "" || token.AccessToken == "" || !strings.EqualFold(token.TokenType, "bearer") || strings.ContainsAny(token.AccessToken, "\r\n") {
		reason := "token_rejected"
		switch token.Error {
		case "incorrect_client_credentials", "redirect_uri_mismatch", "bad_verification_code", "access_denied", "unverified_user_email":
			reason = token.Error
		}
		return application.Profile{}, application.GitHubToken{}, &application.OAuthFailure{Stage: "token_exchange", Reason: reason, Status: http.StatusOK}
	}
	tokenSet := tokenSet(token)
	if !tokenSet.HasScope("public_repo") {
		return application.Profile{}, application.GitHubToken{}, &application.OAuthFailure{Stage: "token_exchange", Reason: "missing_public_repo", Status: http.StatusOK}
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, g.userURL, nil)
	if err != nil {
		return application.Profile{}, application.GitHubToken{}, &application.OAuthFailure{Stage: "user_profile", Reason: "invalid_request", Status: 0}
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	var profile githubProfile
	if err := g.request(req, &profile, "user_profile"); err != nil {
		return application.Profile{}, application.GitHubToken{}, err
	}
	if profile.ID <= 0 || strings.TrimSpace(profile.Login) == "" {
		return application.Profile{}, application.GitHubToken{}, &application.OAuthFailure{Stage: "user_profile", Reason: "invalid_profile", Status: http.StatusOK}
	}
	return application.Profile(profile), tokenSet, nil
}

func tokenSet(token githubTokenPayload) application.GitHubToken {
	var accessExpires, refreshExpires *time.Time
	if token.AccessTokenExpiresIn > 0 {
		expires := time.Now().UTC().Add(time.Duration(token.AccessTokenExpiresIn) * time.Second)
		accessExpires = &expires
	}
	if token.RefreshTokenExpiresIn > 0 {
		expires := time.Now().UTC().Add(time.Duration(token.RefreshTokenExpiresIn) * time.Second)
		refreshExpires = &expires
	}
	return application.GitHubToken{AccessToken: token.AccessToken, RefreshToken: token.RefreshToken,
		AccessTokenExpiresAt: accessExpires, RefreshTokenExpiresAt: refreshExpires,
		Scopes: strings.Fields(token.Scope)}
}

func networkReason(err error, fallback string) string {
	var networkError net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.As(err, &networkError) && networkError.Timeout() {
		return "timeout"
	}
	return fallback
}

func (g *GitHubOAuth) request(req *http.Request, target any, stage string) error {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "GitDaily")
	resp, err := g.Client.Do(req)
	if err != nil {
		// Network errors can contain URLs. Do not propagate credentials or authorization codes to logs.
		return &application.OAuthFailure{Stage: stage, Reason: networkReason(err, "network_error"), Status: 0}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &application.OAuthFailure{Stage: stage, Reason: "http_rejected", Status: resp.StatusCode}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(target); err != nil {
		return &application.OAuthFailure{Stage: stage, Reason: networkReason(err, "invalid_response"), Status: resp.StatusCode}
	}
	return nil
}

type githubProfile struct {
	ID        int64   `json:"id"`
	Login     string  `json:"login"`
	Name      *string `json:"name"`
	AvatarURL *string `json:"avatar_url"`
}

type githubTokenPayload struct {
	AccessToken           string `json:"access_token"`
	RefreshToken          string `json:"refresh_token"`
	AccessTokenExpiresIn  int64  `json:"expires_in"`
	RefreshTokenExpiresIn int64  `json:"refresh_token_expires_in"`
	Scope                 string `json:"scope"`
	TokenType             string `json:"token_type"`
	Error                 string `json:"error"`
}

// WithEndpoints sets the OAuth endpoints before the client is used.
func (g *GitHubOAuth) WithEndpoints(tokenURL, userURL string) *GitHubOAuth {
	g.tokenURL, g.userURL = tokenURL, userURL
	return g
}
