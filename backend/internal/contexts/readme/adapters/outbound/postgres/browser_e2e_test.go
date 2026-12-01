package postgres

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"gitdaily/api/internal/adapters/outbound/githubapi"
	projectsdb "gitdaily/api/internal/contexts/catalog/adapters/outbound/postgres"
	"gitdaily/api/internal/contexts/readme/adapters/outbound/renderer"
	projecttasksdb "gitdaily/api/internal/scheduling/projecttasks/adapters/postgres"

	modulehttp "gitdaily/api/internal/contexts/readme/adapters/inbound/http"

	"gitdaily/api/internal/contexts/readme/application/getreadme"
	"gitdaily/api/internal/contexts/readme/application/syncreadmes"
	"gitdaily/api/internal/testutil"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// TestReadmeBrowserFixture serves real synchronized data for browser E2E.
// Opt in with README_E2E_ADDR=127.0.0.1:18080 and TEST_DATABASE_URL.
// All writes use an isolated schema, removed after POST /__e2e/stop.
func TestReadmeBrowserFixture(t *testing.T) {
	addr := os.Getenv("README_E2E_ADDR")
	if addr == "" {
		t.Skip("set README_E2E_ADDR to serve the browser fixture")
	}
	ctx := context.Background()
	pool, provider := readmeTestDatabase(t)
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO projects(visibility,id,github_name,github_full_name,github_description,topics) VALUES
 ('public','demo/ready','README Demo','demo/ready','README synchronization E2E','{}'),
 ('public','demo/missing','Missing README','demo/missing','Missing README E2E','{}'),
 ('public','demo/failed','Failed README','demo/failed','Network failure E2E','{}')`); err != nil {
		t.Fatal(err)
	}
	const markdown = `# README Demo

Technical documentation stays visible.

![Project logo](https://raw.githubusercontent.com/github/explore/main/topics/go/go.png)

## Sponsors
![Sponsor promotion](https://avatars.githubusercontent.com/u/1?v=4)

## Support
Technical support: use the issue tracker.

## Contributing
Run the tests before submitting a patch.

## Demo video
<video controls src="https://example.com/demo.mp4"></video>

<p><img src="https://avatars.githubusercontent.com/u/1?v=4"><img src="https://avatars.githubusercontent.com/u/2?v=4"><img src="https://avatars.githubusercontent.com/u/3?v=4"></p>

## Usage
Install the package and start the server.
`
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/commits") {
			_, _ = w.Write([]byte(`[{"sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}]`))
			return
		}
		if strings.Contains(r.URL.Path, "/missing/") {
			w.WriteHeader(404)
			return
		}
		if strings.Contains(r.URL.Path, "/failed/") {
			w.WriteHeader(500)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"name": "README.md", "path": "README.md", "sha": "blob", "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(markdown))})
	}))
	defer upstream.Close()
	store := NewRepository(testutil.GORM(t, pool), renderer.New(), projecttasksdb.NewStore)
	service := syncreadmes.New(store, githubapi.NewClient(upstream.URL, ""))
	if err := service.Execute(ctx); err == nil {
		t.Fatal("fixture should include a failed fetch")
	}
	// Insert after synchronization so the pending case is never attempted.
	if _, err := pool.Exec(ctx, `INSERT INTO projects(visibility,id,github_name,github_full_name,topics) VALUES('public','demo/pending','Pending README','demo/pending','{}')`); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"demo/ready": "ready", "demo/missing": "missing", "demo/failed": "failed", "demo/pending": "pending"} {
		state, err := store.queries.GetReadmeSyncState(ctx, id)
		if err != nil || state.Status != want {
			t.Fatalf("fixture %s: want %s, got %s (%v)", id, want, state.Status, err)
		}
	}
	handler := modulehttp.NewHandler(getreadme.New(store, projectsdb.NewRepository(testutil.GORM(t, pool), projecttasksdb.NewStore)))
	router := gin.New()
	router.GET("/api/v1/projects/:owner/:repo", handler.Detail)
	done := make(chan struct{}, 1)
	router.POST("/__e2e/stop", func(c *gin.Context) {
		c.Status(204)
		select {
		case done <- struct{}{}:
		default:
		}
	})
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: router, ReadHeaderTimeout: 5 * time.Second}
	defer server.Close()
	go server.Serve(listener)
	t.Log("README browser E2E fixture ready at", listener.Addr())
	select {
	case <-done:
	case <-time.After(15 * time.Minute):
		t.Fatal("browser fixture timed out")
	}
}
