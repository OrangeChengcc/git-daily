package http

import (
	"context"
	"errors"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"net/url"
	"testing"
	"time"
)

func TestLoginWorkflowWithoutHTTP(t *testing.T) {
	ctx := context.Background()
	store := &memoryStore{flows: map[string]application.Flow{}, sessions: map[string]application.Session{}}
	users := &fakeUsers{user: application.User{ID: "local-user"}}
	oauth := &fakeOAuth{}
	service := application.NewService(users, store, oauth, nil, time.Hour)
	previous := application.RandomToken()
	store.sessions[previous] = application.Session{UserID: users.user.ID, ExpiresAt: time.Now().Add(time.Hour)}
	start, err := service.BeginLogin(ctx, "/trending?period=weekly")
	if err != nil {
		t.Fatal(err)
	}
	authorization, err := url.Parse(start.AuthorizationURL)
	if err != nil {
		t.Fatal(err)
	}
	input := application.CompleteLoginInput{State: authorization.Query().Get("state"), BrowserToken: start.BrowserToken, Code: "test-code", PreviousSession: previous}
	result, err := service.CompleteLogin(ctx, input)
	if err != nil || !result.FlowConsumed || result.ReturnTo != "/trending?period=weekly" || !application.ValidToken(result.SessionToken) {
		t.Fatal("login did not return a usable session", err)
	}
	if _, exists := store.sessions[previous]; exists {
		t.Fatal("previous session was retained")
	}
	user, err := service.CurrentUser(ctx, result.SessionToken)
	if err != nil || user.ID != users.user.ID {
		t.Fatal("new session cannot resolve its user", err)
	}
	if _, err := service.CompleteLogin(ctx, input); err == nil {
		t.Fatal("consumed authorization flow was replayed")
	}
	if err := service.Logout(ctx, result.SessionToken); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CurrentUser(ctx, result.SessionToken); !errors.Is(err, application.ErrNotFound) {
		t.Fatal("revoked session remains usable", err)
	}
}

func TestCurrentUserOutageDoesNotBecomeLoggedOut(t *testing.T) {
	store := &memoryStore{fail: true}
	service := application.NewService(&fakeUsers{}, store, nil, nil, time.Hour)
	_, err := service.CurrentUser(context.Background(), application.RandomToken())
	if err == nil || errors.Is(err, application.ErrNotFound) {
		t.Fatal("storage outage must remain distinguishable from an invalid session", err)
	}
}
