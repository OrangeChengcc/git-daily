package githubapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	source "gitdaily/api/internal/shared/github"
)

const validRepository = `{"id":42,"name":"repo","full_name":"owner/repo","html_url":"https://github.com/owner/repo","clone_url":"https://github.com/owner/repo.git","ssh_url":"git@github.com:owner/repo.git","subscribers_count":0,"visibility":"public","disabled":false,"fork":true,"is_template":true,"stargazers_count":0,"forks_count":0,"owner":{"login":"owner","avatar_url":"https://avatars.githubusercontent.com/u/42"},"license":{"spdx_id":"MIT"},"organization":{"id":99},"size":123,"temp_clone_token":"not-to-store","created_at":"2020-01-01T00:00:00Z","updated_at":"2025-01-01T00:00:00Z","pushed_at":"2025-01-01T00:00:00Z","topics":null}`

func TestSharedPauseStopsReadmeBetweenRequests(t *testing.T) {
	pause := &source.Pause{}
	var calledReadme atomic.Bool
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/commits") {
			pause.Extend(time.Now().Add(time.Hour))
			_, _ = w.Write([]byte(`[{"sha":"0123456789abcdef0123456789abcdef01234567"}]`))
			return
		}
		calledReadme.Store(true)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer upstream.Close()
	client := NewClient(upstream.URL, "")
	client.UsePause(pause)
	_, err := client.GetREADME(context.Background(), "owner/repo")
	var limited *RateLimitError
	if !errors.As(err, &limited) || calledReadme.Load() {
		t.Fatal("shared pause did not stop the next HTTP request", err, calledReadme.Load())
	}
}

func TestGetRepository(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo" || r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
			t.Error("missing path or GitHub headers")
		}
		_, _ = w.Write([]byte(validRepository))
	}))
	defer server.Close()
	repo, err := NewClient(server.URL, "test-token").GetRepository(context.Background(), "owner/repo")
	if err != nil {
		t.Fatal(err)
	}
	if repo.Name != "repo" || repo.FullName != "owner/repo" || repo.HTMLURL != "https://github.com/owner/repo" || repo.CloneURL != "https://github.com/owner/repo.git" || repo.SSHURL != "git@github.com:owner/repo.git" || repo.SubscribersCount == nil || *repo.SubscribersCount != 0 || repo.Visibility != "public" || repo.Disabled || !repo.Fork || !repo.IsTemplate {
		t.Fatal("selected top-level metadata not decoded correctly")
	}
	if repo.Owner == nil || repo.Owner.Login != "owner" || repo.Owner.AvatarURL != "https://avatars.githubusercontent.com/u/42" || repo.License == nil || repo.License.SPDXID != "MIT" {
		t.Fatal("requested owner/license data not decoded")
	}
	encoded, err := json.Marshal(repositoryWire(repo))
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	for _, ignored := range []string{"organization", "size", "temp_clone_token"} {
		if _, exists := fields[ignored]; exists {
			t.Fatalf("unexpected retained field: %s", ignored)
		}
	}
	if repo.Stars == nil || *repo.Stars != 0 || repo.Topics == nil {
		t.Fatal("zero counts and empty topics must remain valid")
	}
}

func TestGetREADME(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing authorization")
		}
		switch r.URL.Path {
		case "/repos/owner/repo/commits":
			if r.URL.Query().Get("per_page") != "1" {
				t.Error("must request the current commit")
			}
			_, _ = w.Write([]byte(`[{"sha":"` + commit + `"}]`))
		case "/repos/owner/repo/readme":
			if r.URL.Query().Get("ref") != commit {
				t.Error("README must use a repository commit, not its blob SHA")
			}
			_, _ = w.Write([]byte(`{"name":"README.md","path":"docs/README.md","sha":"blob-sha","encoding":"base64","content":"IyBIZWxsbyBXb3JsZAo="}`))
		default:
			t.Error("unexpected GitHub path")
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	readme, err := NewClient(server.URL, "test-token").GetREADME(context.Background(), "owner/repo")
	if err != nil || readme.Content != "# Hello World\n" || readme.CommitSHA != commit || readme.SHA != "blob-sha" || readme.Path != "docs/README.md" {
		t.Fatal("README was not decoded or pinned", err)
	}
}

func TestRejectsBadUpstreamResponses(t *testing.T) {
	for _, test := range []struct {
		name   string
		status int
		body   string
	}{
		{"rate limit", 429, `{"message":"limited"}`},
		{"server failure", 503, "upstream unavailable"},
		{"invalid JSON", 200, "invalid"},
		{"missing metadata", 200, `{"id":42}`},
		{"null counts", 200, `{"id":42,"stargazers_count":null,"forks_count":null}`},
		{"missing subscribers", 200, strings.Replace(validRepository, `"subscribers_count":0`, `"subscribers_count":null`, 1)},
		{"negative subscribers", 200, strings.Replace(validRepository, `"subscribers_count":0`, `"subscribers_count":-1`, 1)},
		{"unknown visibility", 200, strings.Replace(validRepository, `"visibility":"public"`, `"visibility":"unknown"`, 1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			if _, err := NewClient(server.URL, "").GetRepository(context.Background(), "owner/repo"); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestRejectsRedirectsAndInvalidIDs(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		http.Redirect(w, r, "/redirected", http.StatusFound)
	}))
	defer server.Close()
	client := NewClient(server.URL, "secret")
	if _, err := client.GetRepository(context.Background(), "owner/repo"); err == nil {
		t.Fatal("redirect must fail")
	}
	if requests != 1 {
		t.Fatal("credential-bearing redirects must not be followed")
	}
	if _, err := client.GetRepository(context.Background(), "../outside"); err == nil {
		t.Fatal("invalid identifier must fail")
	}
}

func TestGetRepositoryResolvesPermanentMove(t *testing.T) {
	for _, absolute := range []bool{false, true} {
		requests := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests++
			if r.Header.Get("Authorization") != "Bearer secret" || r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
				t.Error("missing GitHub request headers")
			}
			switch r.URL.Path {
			case "/api/v3/repos/old/repo":
				location := "/api/v3/repositories/42"
				if absolute {
					location = "http://" + r.Host + location
				}
				w.Header().Set("Location", location)
				w.WriteHeader(http.StatusMovedPermanently)
			case "/api/v3/repositories/42":
				_, _ = w.Write([]byte(strings.ReplaceAll(validRepository, "owner/repo", "new/repo")))
			default:
				t.Error("unexpected request", r.URL.Path)
				w.WriteHeader(404)
			}
		}))
		repo, err := NewClient(server.URL+"/api/v3", "secret").GetRepository(context.Background(), "old/repo")
		server.Close()
		if err != nil || repo.ID != 42 || repo.FullName != "new/repo" || requests != 2 {
			t.Fatal("must recover a moved repository from the configured API's numeric endpoint", repo, requests, err)
		}
	}
}

func TestGetRepositoryRejectsUnsafeMoveLocations(t *testing.T) {
	external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("credentials must never be sent to another origin")
	}))
	defer external.Close()
	for _, location := range []string{
		"", external.URL + "/repositories/42", "//attacker.invalid/repositories/42",
		"/outside", "/repos/new/repo", "/api/v3/repositories/42", "/repositories/0",
		"/repositories/-42", "/repositories/+42", "/repositories/042", "/repositories/9223372036854775808",
		"/repositories/42/commits", "/repositories/42?token=secret", "/repositories/42?",
		"/repositories/42#fragment", "/repositories/%34%32", "/repositories/42/../43",
		"https://user:secret@api.github.com/repositories/42",
	} {
		t.Run(location, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				w.Header().Set("Location", location)
				w.WriteHeader(http.StatusMovedPermanently)
			}))
			defer server.Close()
			_, err := NewClient(server.URL, "secret").GetRepository(context.Background(), "old/repo")
			if err == nil || requests != 1 || strings.Contains(err.Error(), "secret") {
				t.Fatal("unsafe move must fail without following the location or logging secrets", requests, err)
			}
		})
	}
}

func TestGetRepositoryByIDValidatesIdentityAndRejectsRedirects(t *testing.T) {
	for _, test := range []struct {
		name   string
		id     int64
		status int
		body   string
		valid  bool
	}{
		{"valid", 42, 200, validRepository, true},
		{"zero", 0, 200, validRepository, false},
		{"negative", -42, 200, validRepository, false},
		{"different repository", 43, 200, validRepository, false},
		{"missing metadata", 42, 200, `{"id":42}`, false},
		{"deleted", 42, 404, `{}`, false},
		{"redirect loop", 42, 301, `{}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				if !strings.HasPrefix(r.URL.Path, "/repositories/") {
					t.Error("must use the numeric endpoint")
				}
				w.Header().Set("Location", "/repositories/42")
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			_, err := NewClient(server.URL, "secret").GetRepositoryByID(context.Background(), test.id)
			if (err == nil) != test.valid || requests > 1 || (test.id <= 0 && requests != 0) {
				t.Fatal("must validate numeric identity and never follow another redirect", requests, err)
			}
		})
	}
}

func TestCanceledRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewClient("http://127.0.0.1:1", "").GetRepository(ctx, "owner/repo"); err == nil {
		t.Fatal("canceled request must fail")
	}
}

func TestEmptyRepositoryCanHaveNoPushTimestamp(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Replace(validRepository, `"pushed_at":"2025-01-01T00:00:00Z"`, `"pushed_at":null`, 1)))
	}))
	defer server.Close()
	repo, err := NewClient(server.URL, "").GetRepository(context.Background(), "owner/empty")
	if err != nil || !repo.PushedAt.IsZero() {
		t.Fatal("empty repositories should retain metadata even without a push timestamp", err)
	}
}

func TestNullableOwnerAndLicense(t *testing.T) {
	payload := strings.Replace(validRepository, `"owner":{"login":"owner","avatar_url":"https://avatars.githubusercontent.com/u/42"}`, `"owner":null`, 1)
	payload = strings.Replace(payload, `"license":{"spdx_id":"MIT"}`, `"license":null`, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(payload)) }))
	defer server.Close()
	repo, err := NewClient(server.URL, "").GetRepository(context.Background(), "owner/repo")
	if err != nil || repo.Owner != nil || repo.License != nil {
		t.Fatal("null optional metadata must be accepted", err)
	}
}

func TestSearchRepositories(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/search/repositories" || q.Get("q") != "stars:>=10000 fork:false is:public" || q.Get("sort") != "stars" || q.Get("order") != "desc" || q.Get("per_page") != "100" || q.Get("page") != "2" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("incorrect search request")
		}
		_, _ = w.Write([]byte(`{"total_count":1000,"incomplete_results":false,"items":[{"id":42,"full_name":"owner/repo"}]}`))
	}))
	defer server.Close()
	client := NewClient(server.URL, "test-token")
	result, err := client.SearchRepositories(context.Background(), "stars:>=10000 fork:false is:public", 2)
	if err != nil || result.TotalCount != 1000 || len(result.Items) != 1 || result.Items[0].ID != 42 {
		t.Fatal("search discovery failed", err)
	}
	if _, err := client.SearchRepositories(context.Background(), "q", 11); err == nil {
		t.Fatal("must reject pages above GitHub's result limit")
	}
}

func TestRejectsIncompleteSearch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"total_count":1000,"incomplete_results":true,"items":[]}`))
	}))
	defer server.Close()
	if _, err := NewClient(server.URL, "").SearchRepositories(context.Background(), "q", 1); err == nil {
		t.Fatal("incomplete search must be retried, not accepted as a full page")
	}
}

func TestStructuredRateLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	_, err := NewClient(server.URL, "").GetRepository(context.Background(), "owner/repo")
	var limited *RateLimitError
	if !errors.As(err, &limited) || time.Until(limited.RetryAt) < 29*time.Second {
		t.Fatal("must expose a retry time to bulk import and sync", err)
	}
}

func TestHeaderlessSecondaryRateLimit(t *testing.T) {
	for _, tc := range []struct {
		message string
		limited bool
	}{
		{"You have exceeded a secondary rate limit. Please wait a few minutes.", true},
		{"API rate limit exceeded for user", true},
		{"Resource not accessible by personal access token", false},
	} {
		t.Run(tc.message, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-RateLimit-Remaining", "29")
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]string{"message": tc.message})
			}))
			defer server.Close()
			_, err := NewClient(server.URL, "").GetRepository(context.Background(), "owner/repo")
			var limited *RateLimitError
			if errors.As(err, &limited) != tc.limited {
				t.Fatal("wrong 403 classification", err)
			}
			if tc.limited && time.Until(limited.RetryAt) < 2*time.Minute {
				t.Fatal("secondary limits need a cooling period")
			}
		})
	}
}
