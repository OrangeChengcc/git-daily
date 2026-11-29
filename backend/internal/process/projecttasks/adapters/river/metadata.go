package riverjobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"gitdaily/api/internal/contracts/github"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"
)

const metadataQueue = "project_metadata"

type metadataArgs struct {
	ProjectID string `json:"project_id"`
}

func (metadataArgs) Kind() string { return metadataQueue }

type metadataWorker struct {
	river.WorkerDefaults[metadataArgs]
	ready <-chan struct{}
	sync  func(context.Context, string) error
}

func (w *metadataWorker) Work(ctx context.Context, job *river.Job[metadataArgs]) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-w.ready:
	}
	err := w.sync(ctx, job.Args.ProjectID)
	var limited *github.RateLimitError
	if errors.As(err, &limited) {
		return river.JobSnooze(max(time.Second, time.Until(limited.RetryAt)))
	}
	return err
}

type MetadataQueue struct {
	db     *sql.DB
	client *river.Client[*sql.Tx]
}

func NewMetadataQueue(db *sql.DB, ready <-chan struct{}, sync func(context.Context, string) error) (*MetadataQueue, error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &metadataWorker{ready: ready, sync: sync})
	client, err := river.NewClient(riverdatabasesql.New(db), &river.Config{
		PollOnly:          true,
		FetchCooldown:     300 * time.Millisecond,
		FetchPollInterval: 300 * time.Millisecond,
		JobTimeout:        10 * time.Minute,
		Queues:            map[string]river.QueueConfig{metadataQueue: {MaxWorkers: 1}},
		Workers:           workers,
	})
	if err != nil {
		return nil, err
	}
	return &MetadataQueue{db: db, client: client}, nil
}

func Migrate(ctx context.Context, db *sql.DB) error {
	migrator, err := rivermigrate.New(riverdatabasesql.New(db), nil)
	if err != nil {
		return err
	}
	_, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}

func (q *MetadataQueue) Start(ctx context.Context) error {
	var table sql.NullString
	if err := q.db.QueryRowContext(ctx, "SELECT to_regclass('river_job')::text").Scan(&table); err != nil {
		return fmt.Errorf("check River schema: %w", err)
	}
	if !table.Valid {
		return errors.New("River schema unavailable; run make db-migrate")
	}
	return q.client.Start(ctx)
}

func (q *MetadataQueue) Stop(ctx context.Context) error {
	return q.client.StopAndCancel(ctx)
}

// EnqueueDue uses the durable project schedule populated by Catalog, database
// triggers and the CLI. Selection and insertion commit together, so a failed
// enqueue leaves the project eligible for the next pass.
func (q *MetadataQueue) EnqueueDue(ctx context.Context, limit int32) (int, error) {
	tx, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, `SELECT t.project_id FROM project_tasks t
WHERE t.task_type = 'metadata'
  AND ((t.status <> 'processing' AND t.next_run_at <= now())
    OR (t.status = 'processing' AND t.lease_until <= now()))
ORDER BY (t.last_attempted_at IS NULL AND t.failure_count = 0) DESC, t.next_run_at NULLS LAST, t.project_id
LIMIT $1 FOR UPDATE OF t SKIP LOCKED`, limit)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	opts := &river.InsertOpts{
		Queue: metadataQueue,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	}
	var jobs []river.InsertManyParams
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		jobs = append(jobs, river.InsertManyParams{Args: metadataArgs{ProjectID: id}, InsertOpts: opts})
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(jobs) == 0 {
		return 0, nil
	}
	results, err := q.client.InsertManyTx(ctx, tx, jobs)
	if err != nil {
		return 0, err
	}
	inserted := 0
	for _, result := range results {
		if !result.UniqueSkippedAsDuplicate {
			inserted++
		}
	}
	return inserted, tx.Commit()
}
