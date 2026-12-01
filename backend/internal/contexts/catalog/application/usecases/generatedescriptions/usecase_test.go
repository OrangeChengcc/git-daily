package generatedescriptions

import (
	"context"
	projecttasksapp "gitdaily/api/internal/scheduling/projecttasks/application"
	"reflect"
	"testing"
	"time"
)

type fakeStore struct {
	jobs        []Job
	ready       map[string]string
	failed      []string
	skipped     []string
	released    bool
	invalidated int
}

func (f *fakeStore) Release(context.Context, []projecttasksapp.Claim) error {
	f.released = true
	return nil
}
func (f *fakeStore) ClaimJobs(context.Context, int32) ([]Job, error) {
	return f.jobs, nil
}
func (f *fakeStore) MarkDescriptionReady(_ context.Context, job Job, value string) (bool, error) {
	f.ready[job.ProjectID] = value
	return true, nil
}
func (f *fakeStore) MarkDescriptionFailed(_ context.Context, job Job, _ time.Duration, _ string) error {
	f.failed = append(f.failed, job.ProjectID)
	return nil
}
func (f *fakeStore) MarkDescriptionSkipped(_ context.Context, job Job, _ string) error {
	f.skipped = append(f.skipped, job.ProjectID)
	return nil
}

type fakeGenerator struct {
	result map[string]string
	seen   []Job
}

func (f *fakeGenerator) Generate(_ context.Context, jobs []Job) (map[string]string, error) {
	f.seen = append([]Job{}, jobs...)
	return f.result, nil
}

type fakeDescriptionCache struct{ invalidations int }

func (f *fakeDescriptionCache) Invalidate(context.Context) error {
	f.invalidations++
	return nil
}

func TestServiceProcessesOnlyUsableJobs(t *testing.T) {
	store := &fakeStore{
		jobs: []Job{
			{ProjectID: "owner/one", Name: "one", Attempts: 1},
			{ProjectID: "owner/empty", Attempts: 1},
			{ProjectID: "owner/bad", Name: "bad", Attempts: 1},
		},
		ready: make(map[string]string),
	}
	generator := &fakeGenerator{result: map[string]string{
		"owner/one": "Linux内核书籍",
		"owner/bad": "too long description",
	}}
	cache := &fakeDescriptionCache{}
	service := New(store, generator, cache)
	completed, err := service.Execute(context.Background())
	if err == nil {
		t.Fatal("invalid model output should be reported")
	}
	if completed != 1 || !store.released {
		t.Fatalf("unexpected processing result: completed=%d released=%v", completed, store.released)
	}
	if !reflect.DeepEqual(generator.seen, []Job{{ProjectID: "owner/one", Name: "one", Attempts: 1}, {ProjectID: "owner/bad", Name: "bad", Attempts: 1}}) {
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
