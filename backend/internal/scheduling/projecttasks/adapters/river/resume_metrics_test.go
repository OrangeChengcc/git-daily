package riverjobs_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	riverjobs "gitdaily/api/internal/scheduling/projecttasks/adapters/river"
	"gitdaily/api/internal/testutil"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/rivertype"
	"gorm.io/gorm"
)

const resumeMetricsEnv = "RESUME_METRICS"

type metricArgs struct {
	Type    string `json:"type"`
	SleepMS int    `json:"sleep_ms"`
	Seq     int    `json:"seq"`
}

func (metricArgs) Kind() string { return "resume_metric_task" }

type metricWorker struct {
	river.WorkerDefaults[metricArgs]
}

func (w *metricWorker) Work(ctx context.Context, job *river.Job[metricArgs]) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Duration(job.Args.SleepMS) * time.Millisecond):
		return nil
	}
}

type metricJob struct {
	kind    string
	sleepMS int
	seq     int
}

type metricRun struct {
	name       string
	throughput float64
	drain      time.Duration
	p95Wait    map[string]time.Duration
}

func TestResumeSchedulerMetrics(t *testing.T) {
	if os.Getenv(resumeMetricsEnv) != "1" {
		t.Skip("set RESUME_METRICS=1 to run the scheduler benchmark")
	}
	jobs := schedulerWorkload()

	single := runSchedulerConfig(t, "single_queue", jobs, singleQueueConfig(), false)
	split := runSchedulerConfig(t, "split_queues", jobs, splitQueueConfig(), true)

	change := 0.0
	if single.throughput > 0 {
		change = (split.throughput - single.throughput) / single.throughput * 100
	}
	for _, typeName := range []string{"metadata", "readme", "description", "search"} {
		t.Logf("%s p95_wait: single=%s split=%s", typeName, single.p95Wait[typeName], split.p95Wait[typeName])
	}
	t.Logf("throughput: single=%.2f jobs/s split=%.2f jobs/s change=%.1f%%", single.throughput, split.throughput, change)
	t.Logf("drain: single=%s split=%s", single.drain, split.drain)
}

func TestResumeSchedulerIsolationMetrics(t *testing.T) {
	if os.Getenv(resumeMetricsEnv) != "1" {
		t.Skip("set RESUME_METRICS=1 to run the scheduler benchmark")
	}
	jobs := isolationWorkload()
	single := runSchedulerConfig(t, "single_4_workers", jobs, singleQueueConfigWithWorkers(4), false)
	split := runSchedulerConfig(t, "split_4_queues", jobs, splitFourQueueConfig(), true)
	change := waitChange(single.p95Wait["metadata"], split.p95Wait["metadata"])
	t.Logf("metadata p95_wait: single=%s split=%s change=%.1f%%", single.p95Wait["metadata"], split.p95Wait["metadata"], change)
	t.Logf("throughput: single=%.2f jobs/s split=%.2f jobs/s", single.throughput, split.throughput)
}

func TestResumeDuplicateEnqueueMetrics(t *testing.T) {
	if os.Getenv(resumeMetricsEnv) != "1" {
		t.Skip("set RESUME_METRICS=1 to run the duplicate enqueue benchmark")
	}
	_, sqlDB := metricDatabase(t)
	client, err := river.NewClient(riverdatabasesql.New(sqlDB), &river.Config{PollOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	const uniqueJobs = 1000
	const dispatchers = 10
	opts := &river.InsertOpts{Queue: "dedupe", UniqueOpts: river.UniqueOpts{
		ByArgs: true,
		ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		},
	}}
	var attempts, inserted, skipped atomic.Int64
	var wg sync.WaitGroup
	for range dispatchers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			params := make([]river.InsertManyParams, 0, uniqueJobs)
			for i := range uniqueJobs {
				params = append(params, river.InsertManyParams{
					Args:       metricArgs{Type: "dedupe", SleepMS: 1, Seq: i},
					InsertOpts: opts,
				})
			}
			results, err := client.InsertMany(context.Background(), params)
			if err != nil {
				t.Errorf("insert: %v", err)
				return
			}
			attempts.Add(int64(len(params)))
			for _, result := range results {
				if result.UniqueSkippedAsDuplicate {
					skipped.Add(1)
				} else {
					inserted.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	var rows int64
	if err := sqlDB.QueryRow("SELECT count(*) FROM river_job WHERE kind='resume_metric_task'").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	duplicateRows := rows - uniqueJobs
	rate := float64(duplicateRows) / float64(uniqueJobs) * 100
	t.Logf("attempts=%d inserted=%d skipped=%d unique_rows=%d duplicate_rows=%d duplicate_rate=%.2f%%",
		attempts.Load(), inserted.Load(), skipped.Load(), rows, duplicateRows, rate)
}

func TestResumeDuplicateEnqueueDueMetrics(t *testing.T) {
	if os.Getenv(resumeMetricsEnv) != "1" {
		t.Skip("set RESUME_METRICS=1 to run the duplicate enqueue benchmark")
	}
	db, sqlDB := metricDatabase(t)
	const projects = 1000
	const dispatches = 10
	if err := db.Exec(`INSERT INTO projects(visibility,id,github_name,synced_at)
		SELECT 'public','owner/repo'||i,'repo'||i,now() FROM generate_series(1,?) i`, projects).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`UPDATE project_tasks SET status='pending',next_run_at=now(),lease_until=NULL
		WHERE task_type='metadata'`).Error; err != nil {
		t.Fatal(err)
	}
	runtime, err := riverjobs.NewProjectTaskRuntime(sqlDB, riverjobs.ProjectTaskRuntimeOptions{
		MetadataSync:      func(context.Context, string) error { return nil },
		MetadataInterval:  time.Hour,
		MetadataBatchSize: projects,
	})
	if err != nil {
		t.Fatal(err)
	}
	inserted := 0
	for range dispatches {
		count, err := runtime.EnqueueDue(context.Background(), projects)
		if err != nil {
			t.Fatal(err)
		}
		inserted += count
	}
	var rows int64
	if err := sqlDB.QueryRow("SELECT count(*) FROM river_job WHERE kind='project_metadata'").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	attempts := dispatches * projects
	duplicateRows := rows - projects
	rate := float64(duplicateRows) / float64(projects) * 100
	t.Logf("attempts=%d inserted=%d unique_rows=%d duplicate_rows=%d duplicate_rate=%.2f%%",
		attempts, inserted, rows, duplicateRows, rate)
}

func schedulerWorkload() []metricJob {
	jobs := make([]metricJob, 0, 414)
	for i := range 14 {
		jobs = append(jobs, metricJob{kind: "readme", sleepMS: 300, seq: i})
	}
	for i := range 200 {
		jobs = append(jobs, metricJob{kind: "metadata", sleepMS: 10, seq: i})
	}
	for i := range 100 {
		jobs = append(jobs, metricJob{kind: "description", sleepMS: 40, seq: i})
	}
	for i := range 100 {
		jobs = append(jobs, metricJob{kind: "search", sleepMS: 80, seq: i})
	}
	return jobs
}

func isolationWorkload() []metricJob {
	jobs := make([]metricJob, 0, 54)
	for i := range 4 {
		jobs = append(jobs, metricJob{kind: "readme", sleepMS: 1000, seq: i})
	}
	for i := range 10 {
		jobs = append(jobs, metricJob{kind: "metadata", sleepMS: 10, seq: i})
	}
	for i := range 20 {
		jobs = append(jobs, metricJob{kind: "description", sleepMS: 40, seq: i})
	}
	for i := range 20 {
		jobs = append(jobs, metricJob{kind: "search", sleepMS: 80, seq: i})
	}
	return jobs
}

func singleQueueConfig() map[string]river.QueueConfig {
	return map[string]river.QueueConfig{"single": {MaxWorkers: 14}}
}

func singleQueueConfigWithWorkers(workers int) map[string]river.QueueConfig {
	return map[string]river.QueueConfig{"single": {MaxWorkers: workers}}
}

func splitQueueConfig() map[string]river.QueueConfig {
	queues := map[string]river.QueueConfig{
		"metadata":    {MaxWorkers: 1},
		"readme":      {MaxWorkers: 1},
		"description": {MaxWorkers: 1},
		"search":      {MaxWorkers: 1},
	}
	for i := range 10 {
		queues[fmt.Sprintf("idle_%02d", i)] = river.QueueConfig{MaxWorkers: 1}
	}
	return queues
}

func splitFourQueueConfig() map[string]river.QueueConfig {
	return map[string]river.QueueConfig{
		"metadata":    {MaxWorkers: 1},
		"readme":      {MaxWorkers: 1},
		"description": {MaxWorkers: 1},
		"search":      {MaxWorkers: 1},
	}
}

func waitChange(before, after time.Duration) float64 {
	if before <= 0 {
		return 0
	}
	return float64(before-after) / float64(before) * 100
}

func runSchedulerConfig(t *testing.T, name string, jobs []metricJob, queues map[string]river.QueueConfig, split bool) metricRun {
	t.Helper()
	db, sqlDB := metricDatabase(t)
	workers := river.NewWorkers()
	river.AddWorker(workers, &metricWorker{})
	client, err := river.NewClient(riverdatabasesql.New(sqlDB), &river.Config{
		PollOnly:          true,
		FetchCooldown:     10 * time.Millisecond,
		FetchPollInterval: 10 * time.Millisecond,
		JobTimeout:        time.Minute,
		Queues:            queues,
		Workers:           workers,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := insertMetricJobs(context.Background(), client, jobs, split); err != nil {
		t.Fatal(err)
	}
	startCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := client.Start(startCtx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stopCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_ = client.Stop(stopCtx)
	}()
	waitCompleted(t, sqlDB, len(jobs))

	var drainSeconds float64
	if err := sqlDB.QueryRow(`SELECT EXTRACT(EPOCH FROM (max(finalized_at)-min(created_at)))
		FROM river_job WHERE kind='resume_metric_task' AND state='completed'`).Scan(&drainSeconds); err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Kind  string
		Wait  float64
		Total float64
	}
	if err := db.WithContext(startCtx).Raw(`SELECT args->>'type' AS kind,
		EXTRACT(EPOCH FROM (attempted_at-created_at))*1000 AS wait,
		EXTRACT(EPOCH FROM (finalized_at-created_at))*1000 AS total
		FROM river_job WHERE kind='resume_metric_task' AND state='completed'`).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	waits := map[string][]float64{}
	for _, row := range rows {
		waits[row.Kind] = append(waits[row.Kind], row.Wait)
	}
	p95 := map[string]time.Duration{}
	for kind, values := range waits {
		sort.Float64s(values)
		index := int(float64(len(values))*0.95) - 1
		if index < 0 {
			index = 0
		}
		p95[kind] = time.Duration(values[index] * float64(time.Millisecond))
	}
	throughput := float64(len(rows)) / drainSeconds
	t.Logf("%s: jobs=%d drain=%s throughput=%.2f jobs/s", name, len(rows), time.Duration(drainSeconds*float64(time.Second)), throughput)
	return metricRun{name: name, throughput: throughput, drain: time.Duration(drainSeconds * float64(time.Second)), p95Wait: p95}
}

func insertMetricJobs(ctx context.Context, client *river.Client[*sql.Tx], jobs []metricJob, split bool) error {
	params := make([]river.InsertManyParams, 0, len(jobs))
	for _, job := range jobs {
		queue := "single"
		if split {
			queue = job.kind
		}
		params = append(params, river.InsertManyParams{
			Args:       metricArgs{Type: job.kind, SleepMS: job.sleepMS, Seq: job.seq},
			InsertOpts: &river.InsertOpts{Queue: queue},
		})
	}
	_, err := client.InsertMany(ctx, params)
	return err
}

func waitCompleted(t *testing.T, sqlDB *sql.DB, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for {
		var got int
		if err := sqlDB.QueryRow("SELECT count(*) FROM river_job WHERE kind='resume_metric_task' AND state='completed'").Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("completed jobs = %d, want %d", got, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func metricDatabase(t *testing.T) (*gorm.DB, *sql.DB) {
	t.Helper()
	_, db := testutil.Database(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := riverjobs.Migrate(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	return db, sqlDB
}
