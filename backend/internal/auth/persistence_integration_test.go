package auth

import (
	"reflect"
	"testing"

	"gitdaily/api/internal/testutil"
)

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
