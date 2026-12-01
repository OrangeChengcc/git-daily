package http

import (
	"context"
	"errors"
	"gitdaily/api/internal/contexts/auth/application/identity"
	"net/url"
	"testing"
	"time"
)

func TestLoginWorkflowWithoutHTTP(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{flows: map[string]identity.Flow{}, sessions: map[string]identity.Session{}}
	users := &fakeUsers{user: identity.User{ID: "local-user"}}
	oauth := &fakeOAuth{}
	services := newServices(users, store, oauth, nil, time.Hour)
	previous := identity.RandomToken()
	store.sessions[previous] = identity.Session{UserID: users.user.ID, ExpiresAt: time.Now().Add(time.Hour)}
	start, err := services.BeginLogin.Execute(ctx, "/trending?period=weekly")
	if err != nil {
		t.Fatal(err)
	}
	authorization, err := url.Parse(start.AuthorizationURL)
	if err != nil {
		t.Fatal(err)
	}
	input := identity.CompleteLoginInput{State: authorization.Query().Get("state"), BrowserToken: start.BrowserToken, Code: "test-code", PreviousSession: previous}
	result, err := services.CompleteLogin.Execute(ctx, input)
	if err != nil || !result.FlowConsumed || result.ReturnTo != "/trending?period=weekly" || !identity.ValidToken(result.SessionToken) {
		t.Fatal("login did not return a usable session", err)
	}
	if _, exists := store.sessions[previous]; exists {
		t.Fatal("previous session was retained")
	}
	user, err := services.CurrentUser.Execute(ctx, result.SessionToken)
	if err != nil || user.ID != users.user.ID {
		t.Fatal("new session cannot resolve its user", err)
	}
	if _, err := services.CompleteLogin.Execute(ctx, input); err == nil {
		t.Fatal("consumed authorization flow was replayed")
	}
	if err := services.Logout.Execute(ctx, result.SessionToken); err != nil {
		t.Fatal(err)
	}
	if _, err := services.CurrentUser.Execute(ctx, result.SessionToken); !errors.Is(err, identity.ErrNotFound) {
		t.Fatal("revoked session remains usable", err)
	}
}

func TestCurrentUserOutageDoesNotBecomeLoggedOut(t *testing.T) {
	store := &memoryStore{fail: true}
	services := newServices(&fakeUsers{}, store, nil, nil, time.Hour)
	_, err := services.CurrentUser.Execute(context.Background(), identity.RandomToken())
	if err == nil || errors.Is(err, identity.ErrNotFound) {
		t.Fatal("storage outage must remain distinguishable from an invalid session", err)
	}
}
