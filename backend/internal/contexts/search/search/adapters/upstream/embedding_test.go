package upstream

import (
	"context"
	"encoding/json"
	application "gitdaily/api/internal/contexts/search/search/application"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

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
		if p.Model != "Qwen/Qwen3-Embedding-4B" || p.Dimensions != application.Dimensions || p.EncodingFormat != "float" || len(p.Input) != 2 {
			t.Error("wrong model, dimensions or batch")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"index": 1, "embedding": embeddingTestVector(1)}, map[string]any{"index": 0, "embedding": embeddingTestVector(0)}}})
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

func embeddingTestVector(axis int) []float32 {
	v := make([]float32, application.Dimensions)
	v[axis] = 1
	return v
}
