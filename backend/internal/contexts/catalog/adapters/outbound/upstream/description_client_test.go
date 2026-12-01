package upstream

import (
	"context"
	"encoding/json"
	generatedescriptions "gitdaily/api/internal/contexts/catalog/application/usecases/generatedescriptions"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestDescriptionClientParsesBatchResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatal("missing authorization header")
		}
		var request struct {
			Model string `json:"model"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request.Model != "deepseek-flash" {
			t.Fatalf("invalid request: %+v, %v", request, err)
		}
		response := map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{
				"content": "```json\n{\"items\":[{\"id\":\"owner/repo\",\"description\":\"本地大模型运行器\"}]}\n```",
			}}},
		}
		_ = json.NewEncoder(w).Encode(response)
	}))
	defer server.Close()
	client := NewClient(server.URL, "test-key", "deepseek-flash")
	got, err := client.Generate(context.Background(), []generatedescriptions.Job{{ProjectID: "owner/repo", Name: "repo"}})
	if err != nil || !reflect.DeepEqual(got, map[string]string{"owner/repo": "本地大模型运行器"}) {
		t.Fatalf("unexpected client result: %#v, %v", got, err)
	}
}
