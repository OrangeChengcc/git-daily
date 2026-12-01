package favorites

import (
	"context"
	"errors"
	identityapi "gitdaily/api/internal/contexts/auth/contracts"
	catalogapi "gitdaily/api/internal/contexts/catalog/contracts"

	modulehttp "gitdaily/api/internal/contexts/favorites/adapters/inbound/http"

	"gitdaily/api/internal/contexts/favorites/application/queries/listfavorites"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type savedStore struct {
	byUser map[string][]string
	err    error
}

func (s *savedStore) List(_ context.Context, userID string) ([]string, error) {
	return s.byUser[userID], s.err
}
func (*savedStore) Add(context.Context, string, string) error    { return nil }
func (*savedStore) Remove(context.Context, string, string) error { return nil }

type savedCatalog struct {
	ids   []string
	calls int
	err   error
}

func (s *savedCatalog) ProjectsByIDs(_ context.Context, ids []string) ([]catalogapi.Project, error) {
	s.ids = append([]string(nil), ids...)
	s.calls++
	// Catalog queries have no ordering guarantee and may omit deleted entries.
	return []catalogapi.Project{{ID: "a/first"}, {ID: "b/second"}, {ID: "other/private"}}, s.err
}

func TestFavoriteProjectsAreScopedAndKeepFavoriteOrder(t *testing.T) {
	store := &savedStore{byUser: map[string][]string{"alice": {"b/second", "missing/deleted", "a/first"}, "bob": {"other/private"}}}
	catalog := &savedCatalog{}
	service := listfavorites.New(store, catalog)
	result, err := service.ListProjects(context.Background(), "alice")
	if err != nil || !reflect.DeepEqual(catalog.ids, store.byUser["alice"]) {
		t.Fatal("must query only this user's saved IDs", catalog.ids, err)
	}
	var ids []string
	for _, project := range result.Projects {
		ids = append(ids, project.ID)
	}
	if !reflect.DeepEqual(ids, []string{"b/second", "a/first"}) {
		t.Fatal("unexpected favorite order or leaked project", ids)
	}
	empty, err := service.ListProjects(context.Background(), "empty")
	if err != nil || empty.Projects == nil || len(empty.Projects) != 0 || catalog.calls != 1 {
		t.Fatal("empty favorites must avoid a catalog query", empty, catalog.calls, err)
	}
}

type savedUser struct{ err error }

func (u savedUser) CurrentUser(http.ResponseWriter, *http.Request) (identityapi.User, error) {
	return identityapi.User{ID: "alice"}, u.err
}

func TestFavoriteProjectEndpointRequiresSessionAndDoesNotCache(t *testing.T) {
	store := &savedStore{byUser: map[string][]string{"alice": {"a/first"}}}
	catalog := &savedCatalog{}
	for _, tc := range []struct {
		authErr    error
		storeErr   error
		catalogErr error
		status     int
	}{
		{authErr: identityapi.ErrNotFound, status: 401},
		{authErr: errors.New("private auth details"), status: 503},
		{storeErr: errors.New("private database details"), status: 503},
		{catalogErr: errors.New("private catalog details"), status: 503},
		{status: 200},
	} {
		store.err, catalog.err = tc.storeErr, tc.catalogErr
		handler := modulehttp.NewHandler(listfavorites.New(store, catalog), nil, nil, nil, savedUser{err: tc.authErr}, "https://example.test")
		w := httptest.NewRecorder()
		handler.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/projects", nil))
		if w.Code != tc.status || strings.Contains(w.Body.String(), "private") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("unexpected private endpoint response", w.Code, w.Body.String(), w.Header())
		}
	}
}
