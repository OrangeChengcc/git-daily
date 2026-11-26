package http

import (
	"bytes"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"log/slog"
	"strings"
	"testing"
)

func TestGitHubFailureLoggingAndNetworkMessage(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	h, store, _, oauth := testHandler()
	state, browser := begin(t, h, "/")
	oauth.err = &application.OAuthFailure{Stage: "user_profile", Reason: "timeout", Status: 0}
	w := request(h.Routes(), "GET", "/github/callback?code=test-code&state="+state, browser)
	if w.Code != 302 || !strings.HasSuffix(w.Header().Get("Location"), "error=github_network") || len(store.sessions) != 0 {
		t.Fatal("network failure message or session state incorrect", w.Code, w.Header())
	}
	if !strings.Contains(logs.String(), `"stage":"user_profile"`) || !strings.Contains(logs.String(), `"reason":"timeout"`) ||
		strings.Contains(logs.String(), "test-code") || strings.Contains(logs.String(), state) || strings.Contains(logs.String(), browser.Value) {
		t.Fatal("diagnostic omitted stage or included credentials", logs.String())
	}
}
