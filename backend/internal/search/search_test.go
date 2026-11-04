package search

import (
	"context"
	"encoding/json"
	db "gitdaily/api/internal/platform/postgres/sqlc"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testVector(axis int) []float32 { v := make([]float32, Dimensions); v[axis] = 1; return v }
func TestEmbeddingProtocol(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" || r.Header.Get("Authorization") != "Bearer private-test-key" {
			t.Error("invalid embedding request")
		}
		var p struct {
			Model          string
			Input          []string
			Dimensions     int
			EncodingFormat string `json:"encoding_format"`
		}
		if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
			t.Error(err)
		}
		if p.Model != "Qwen/Qwen3-Embedding-4B" || p.Dimensions != Dimensions || p.EncodingFormat != "float" || len(p.Input) != 2 {
			t.Error("wrong model, dimensions or batch")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"index": 1, "embedding": testVector(1)}, map[string]any{"index": 0, "embedding": testVector(0)}}})
	}))
	defer server.Close()
	v, err := NewClient(server.URL, "private-test-key", "Qwen/Qwen3-Embedding-4B").Embed(context.Background(), []string{"one", "two"})
	if err != nil || len(v) != 2 || v[0][0] != 1 || v[1][1] != 1 {
		t.Fatal("batch order was not respected", err)
	}
}
func TestEmbeddingFailuresDoNotExposeProviderBody(t *testing.T) {
	for _, body := range []string{`{"data":[]}`, `{"data":[{"index":0,"embedding":[1,2]}]}`, `{"data":[{"index":0,"embedding":null}]}`} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
		_, err := NewClient(server.URL, "secret-key", "model").Embed(context.Background(), []string{"x"})
		server.Close()
		if err == nil {
			t.Fatal("accepted malformed vector", body)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		_, _ = w.Write([]byte("private-provider-body secret-key"))
	}))
	defer server.Close()
	_, err := NewClient(server.URL, "secret-key", "model").Embed(context.Background(), []string{"x"})
	if err == nil || strings.Contains(err.Error(), "secret-key") || strings.Contains(err.Error(), "private-provider-body") {
		t.Fatal("provider error was leaked", err)
	}
}
func TestFusionPreservesExactNamesAndCombinesSignals(t *testing.T) {
	ks := []db.SearchKeywordCandidatesRow{{ProjectID: "exact/repo", KeywordScore: 100}, {ProjectID: "both/repo", KeywordScore: 10}, {ProjectID: "keyword/repo", KeywordScore: 1}}
	vs := []db.SearchVectorCandidatesRow{{ProjectID: "semantic/repo", Similarity: .9}, {ProjectID: "both/repo", Similarity: .8}, {ProjectID: "exact/repo", Similarity: .6}}
	got := fuse(ks, vs)
	if len(got) != 4 || got[0].id != "exact/repo" || got[1].id != "both/repo" {
		t.Fatal("exact or combined relevance was lost", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].score > got[i-1].score {
			t.Fatal("unstable ordering")
		}
	}
}
func TestDocumentTracksContentButNotPopularity(t *testing.T) {
	src := db.ListSearchSourcesRow{FullName: "browser/test", GithubDescription: "Browser automation", Readme: "# Browser\n[Tasks](https://example.com)\n```sh\ninstall something\n```"}
	text, hash := document(src)
	if strings.Contains(text, "https://") || strings.Contains(text, "install something") {
		t.Fatal("README noise retained", text)
	}
	src.GithubDescription = "Browser automation with Python"
	_, next := document(src)
	if hash == next {
		t.Fatal("source change did not update hash")
	}
}
