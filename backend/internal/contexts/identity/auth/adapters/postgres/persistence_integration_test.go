package postgres

import (
	"context"
	"errors"
	application "gitdaily/api/internal/contexts/identity/auth/application"
	"gitdaily/api/internal/testutil"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestTokenUpdateLockAndRollbackIntegration(t *testing.T) {
	ctx, database := testutil.Database(t)
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	user, err := NewRepository(database).Upsert(ctx, application.Profile{ID: 456, Login: "locked-token"})
	if err != nil {
		t.Fatal(err)
	}
	var key [32]byte
	first, err := NewTokenRepository(database, key[:])
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewTokenRepository(database, key[:])
	if err != nil {
		t.Fatal(err)
	}
	original := application.GitHubToken{AccessToken: "original", RefreshToken: "refresh", Scopes: []string{"public_repo"}}
	if err := first.SaveGitHubToken(ctx, user.ID, original); err != nil {
		t.Fatal(err)
	}
	locked, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	unlock := func() { once.Do(func() { close(release) }) }
	defer unlock()
	done := make(chan error, 1)
	rollback := errors.New("upstream unavailable")
	go func() {
		_, err := first.UpdateGitHubToken(ctx, user.ID, func(token application.GitHubToken) (application.GitHubToken, error) {
			close(locked)
			select {
			case <-release:
			case <-ctx.Done():
				return application.GitHubToken{}, ctx.Err()
			}
			return application.GitHubToken{AccessToken: "must-not-save"}, rollback
		})
		done <- err
	}()
	select {
	case <-locked:
	case <-ctx.Done():
		t.Fatal("first transaction never acquired the token lock")
	}
	waitCtx, stopWaiting := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stopWaiting()
	_, err = second.UpdateGitHubToken(waitCtx, user.ID, func(token application.GitHubToken) (application.GitHubToken, error) {
		t.Error("a second instance entered the update while the row was locked")
		return token, nil
	})
	if err == nil || waitCtx.Err() == nil {
		t.Fatal("waiting for the lock must honor cancellation", err)
	}
	unlock()
	if err := <-done; !errors.Is(err, rollback) {
		t.Fatal("callback error was not preserved", err)
	}
	updated, err := second.UpdateGitHubToken(ctx, user.ID, func(token application.GitHubToken) (application.GitHubToken, error) {
		if token.AccessToken != original.AccessToken || token.RefreshToken != original.RefreshToken {
			t.Error("failed update changed persisted credentials")
		}
		token.AccessToken = "retry-success"
		return token, nil
	})
	if err != nil || updated.AccessToken != "retry-success" {
		t.Fatal("rollback or cancelled waiter leaked a lock", err)
	}
	if err := first.RevokeGitHubToken(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	_, err = second.UpdateGitHubToken(ctx, user.ID, func(token application.GitHubToken) (application.GitHubToken, error) {
		t.Error("revoked tokens must not be refreshed")
		return token, nil
	})
	if !errors.Is(err, application.ErrNotFound) {
		t.Fatal("revoked token must remain disconnected", err)
	}
}

func TestTokenPersistenceIntegration(t *testing.T) {
	ctx, database := testutil.Database(t)
	q := newQueries(database)
	user, err := q.CreateGitHubUser(ctx, createGitHubUserParams{GithubID: 123, GithubLogin: "gorm-user", RegistrationNumber: 1})
	if err != nil || !user.ID.Valid || !user.CreatedAt.Valid {
		t.Fatal("database defaults must be returned", user, err)
	}
	params := saveGitHubTokenParams{Column1: user.ID, AccessToken: []byte{1, 2, 3}, Scopes: []string{"read:user", "repo,with-comma", `quote"slash\`}}
	if err := q.SaveGitHubToken(ctx, params); err != nil {
		t.Fatal(err)
	}
	token, err := q.GetGitHubToken(ctx, user.ID)
	if err != nil || !reflect.DeepEqual(token.Scopes, params.Scopes) || !reflect.DeepEqual(token.AccessToken, params.AccessToken) || token.AccessTokenExpiresAt.Valid {
		t.Fatal("token arrays, bytes and NULL timestamps must round trip", token, err)
	}
	if err := q.RevokeGitHubToken(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	ids, err := q.ListGitHubTokenUserIDs(ctx)
	if err != nil || len(ids) != 0 {
		t.Fatal("revoked tokens must be excluded", ids, err)
	}
	params.Scopes = []string{}
	if err := q.SaveGitHubToken(ctx, params); err != nil {
		t.Fatal(err)
	}
	token, err = q.GetGitHubToken(ctx, user.ID)
	if err != nil || token.RevokedAt.Valid || len(token.Scopes) != 0 {
		t.Fatal("upsert must clear revocation and allow empty arrays", token, err)
	}
	ids, err = q.ListGitHubTokenUserIDs(ctx)
	if err != nil || len(ids) != 1 || ids[0] != user.ID {
		t.Fatal("active token owner", ids, err)
	}
}
