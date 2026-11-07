package description

import (
	"context"
	"encoding/json"
	"gitdaily/api/internal/projecttasks"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

type fakeDescriptionStore struct {
	jobs        []DescriptionJob
	ready       map[string]string
	failed      []string
	skipped     []string
	released    bool
	invalidated int
}

func (f *fakeDescriptionStore) Release(context.Context, []projecttasks.Claim) error {
	f.released = true
	return nil
}
func (f *fakeDescriptionStore) ReconcileDescriptionInputs(context.Context) error { return nil }
func (f *fakeDescriptionStore) ClaimDescriptionJobs(context.Context, int32) ([]DescriptionJob, error) {
	return f.jobs, nil
}
func (f *fakeDescriptionStore) MarkDescriptionReady(_ context.Context, job DescriptionJob, value string) (bool, error) {
	f.ready[job.ProjectID] = value
	return true, nil
}
func (f *fakeDescriptionStore) MarkDescriptionFailed(_ context.Context, job DescriptionJob, _ time.Duration, _ string) error {
	f.failed = append(f.failed, job.ProjectID)
	return nil
}
func (f *fakeDescriptionStore) MarkDescriptionSkipped(_ context.Context, job DescriptionJob, _ string) error {
	f.skipped = append(f.skipped, job.ProjectID)
	return nil
}

type fakeDescriptionGenerator struct {
	result map[string]string
	seen   []DescriptionJob
}

func (f *fakeDescriptionGenerator) Generate(_ context.Context, jobs []DescriptionJob) (map[string]string, error) {
	f.seen = append([]DescriptionJob{}, jobs...)
	return f.result, nil
}

type fakeDescriptionCache struct{ invalidations int }

func (f *fakeDescriptionCache) Invalidate(context.Context) error {
	f.invalidations++
	return nil
}

func TestServiceProcessesOnlyUsableJobs(t *testing.T) {
	store := &fakeDescriptionStore{
		jobs: []DescriptionJob{
			{ProjectID: "owner/one", Name: "one", Attempts: 1},
			{ProjectID: "owner/empty", Attempts: 1},
			{ProjectID: "owner/bad", Name: "bad", Attempts: 1},
		},
		ready: make(map[string]string),
	}
	generator := &fakeDescriptionGenerator{result: map[string]string{
		"owner/one": "Linux内核书籍",
		"owner/bad": "too long description",
	}}
	cache := &fakeDescriptionCache{}
	service := NewService(store, generator, cache)
	completed, err := service.ProcessBatch(context.Background())
	if err == nil {
		t.Fatal("invalid model output should be reported")
	}
	if completed != 1 || !store.released {
		t.Fatalf("unexpected processing result: completed=%d released=%v", completed, store.released)
	}
	if !reflect.DeepEqual(generator.seen, []DescriptionJob{{ProjectID: "owner/one", Name: "one", Attempts: 1}, {ProjectID: "owner/bad", Name: "bad", Attempts: 1}}) {
		t.Fatalf("empty source was sent to the model: %+v", generator.seen)
	}
	if store.ready["owner/one"] != "Linux内核书籍" || len(store.failed) != 1 || len(store.skipped) != 1 || cache.invalidations != 1 {
		t.Fatalf("unexpected state: ready=%v failed=%v skipped=%v cache=%d", store.ready, store.failed, store.skipped, cache.invalidations)
	}
}

func TestValidDescription(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{"本地大模型运行器", true},
		{"浏览器自动化工具", true},
		{"太短", false},
		{"这是一个非常长的项目简介", false},
		{"中文简介。", false},
		{"hello world", false},
		{"AI智能工具", true},
		{"Linux内核书籍", true},
		{"GitHub访问加速", true},
		{"MCP工具", true},
		{"Linux内核学习资料", false},
		{"Linux", false},
		{"Linux书", false},
		{"Linux 内核", false},
		{"MCP工具。", false},
		{"中文工具123", false},
		{"中文工具🙂", false},
		{"中文工具é", false},
	} {
		t.Run(tc.value, func(t *testing.T) {
			if got := validDescription(tc.value); got != tc.valid {
				t.Fatalf("validDescription(%q)=%v, want %v", tc.value, got, tc.valid)
			}
		})
	}
}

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
	got, err := client.Generate(context.Background(), []DescriptionJob{{ProjectID: "owner/repo", Name: "repo"}})
	if err != nil || !reflect.DeepEqual(got, map[string]string{"owner/repo": "本地大模型运行器"}) {
		t.Fatalf("unexpected client result: %#v, %v", got, err)
	}
}
