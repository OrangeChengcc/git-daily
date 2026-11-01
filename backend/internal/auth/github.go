package auth

import (
	"context"
	"encoding/json"
	"errors"
	"io"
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
	client       *http.Client
}

func NewGitHubOAuth(clientID, clientSecret, callbackURL string) *GitHubOAuth {
	return &GitHubOAuth{
		clientID: clientID, clientSecret: clientSecret, callbackURL: callbackURL,
		authorizeURL: "https://github.com/login/oauth/authorize",
		tokenURL:     "https://github.com/login/oauth/access_token", userURL: "https://api.github.com/user",
		client: &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

func (g *GitHubOAuth) AuthorizationURL(state, challenge string) string {
	values := url.Values{
		"client_id": {g.clientID}, "redirect_uri": {g.callbackURL}, "state": {state},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}
	// No additional scopes: sign-in only needs public GitHub account information.
	return g.authorizeURL + "?" + values.Encode()
}

func (g *GitHubOAuth) Authenticate(ctx context.Context, code, verifier string) (Profile, error) {
	values := url.Values{
		"client_id": {g.clientID}, "client_secret": {g.clientSecret}, "code": {code},
		"redirect_uri": {g.callbackURL}, "code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.tokenURL, strings.NewReader(values.Encode()))
	if err != nil {
		return Profile{}, errors.New("cannot create GitHub token request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var token struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
		Error       string `json:"error"`
	}
	if err := g.request(req, &token); err != nil {
		return Profile{}, err
	}
	if token.Error != "" || token.AccessToken == "" || !strings.EqualFold(token.TokenType, "bearer") || strings.ContainsAny(token.AccessToken, "\r\n") {
		return Profile{}, errors.New("GitHub token exchange rejected")
	}
	req, err = http.NewRequestWithContext(ctx, http.MethodGet, g.userURL, nil)
	if err != nil {
		return Profile{}, errors.New("cannot create GitHub user request")
	}
	req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	var profile Profile
	if err := g.request(req, &profile); err != nil {
		return Profile{}, err
	}
	if profile.ID <= 0 || strings.TrimSpace(profile.Login) == "" {
		return Profile{}, errors.New("invalid GitHub user response")
	}
	// Never persist or return the access token to the browser.
	return profile, nil
}

func (g *GitHubOAuth) request(req *http.Request, target any) error {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "GitDaily")
	resp, err := g.client.Do(req)
	if err != nil {
		// Network errors can contain URLs. Do not propagate credentials or authorization codes to logs.
		return errors.New("GitHub authentication request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("GitHub authentication request rejected")
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(target); err != nil {
		return errors.New("invalid GitHub authentication response")
	}
	return nil
}
