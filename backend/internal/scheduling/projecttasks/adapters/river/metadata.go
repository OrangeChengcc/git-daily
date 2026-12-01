package riverjobs

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	stdsync "sync"
	"time"

	"gitdaily/api/internal/shared/github"

	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverdatabasesql"
	"github.com/riverqueue/river/rivermigrate"
	"github.com/riverqueue/river/rivertype"
)

const metadataQueue = "project_metadata"

const (
	metadataDispatchKind     = "project_metadata_dispatch"
	readmeSyncKind           = "project_readme_sync_batch"
	readmeRenderKind         = "project_readme_render_batch"
	readmeInitializeKind     = "project_readme_initialize"
	descriptionReconcileKind = "project_description_reconcile"
	descriptionBatchKind     = "project_description_batch"
	searchReconcileKind      = "project_search_reconcile"
	searchBatchKind          = "project_search_batch"
	trendingKind             = "discovery_trending_sync"
	top100Kind               = "discovery_top100_sync"
	dailyKind                = "discovery_daily_generate"
	favoritesDispatchKind    = "favorites_sync_dispatch"
	favoritesUserKind        = "favorites_sync_user"
)

type metadataArgs struct {
	ProjectID string `json:"project_id"`
}

func (metadataArgs) Kind() string { return metadataQueue }

type metadataDispatchArgs struct{}

func (metadataDispatchArgs) Kind() string { return metadataDispatchKind }

type readmeSyncArgs struct{}

func (readmeSyncArgs) Kind() string { return readmeSyncKind }

type readmeRenderArgs struct{}

func (readmeRenderArgs) Kind() string { return readmeRenderKind }

type readmeInitializeArgs struct{}

func (readmeInitializeArgs) Kind() string { return readmeInitializeKind }

type descriptionReconcileArgs struct{}

func (descriptionReconcileArgs) Kind() string { return descriptionReconcileKind }

type descriptionBatchArgs struct{}

func (descriptionBatchArgs) Kind() string { return descriptionBatchKind }

type searchReconcileArgs struct{}

func (searchReconcileArgs) Kind() string { return searchReconcileKind }

type searchBatchArgs struct{}

func (searchBatchArgs) Kind() string { return searchBatchKind }

type trendingArgs struct{}

func (trendingArgs) Kind() string { return trendingKind }

type top100Args struct{}

func (top100Args) Kind() string { return top100Kind }

type dailyArgs struct{}

func (dailyArgs) Kind() string { return dailyKind }

type favoritesDispatchArgs struct{}

func (favoritesDispatchArgs) Kind() string { return favoritesDispatchKind }

type favoritesUserArgs struct {
	UserID string `json:"user_id"`
}

func (favoritesUserArgs) Kind() string { return favoritesUserKind }

type metadataWorker struct {
	river.WorkerDefaults[metadataArgs]
	ready <-chan struct{}
	sync  func(context.Context, string) error
}

type trendingWorker struct {
	river.WorkerDefaults[trendingArgs]
	ready  chan struct{}
	once   *stdsync.Once
	syncFn func(context.Context) error
}

func (w *trendingWorker) Work(ctx context.Context, _ *river.Job[trendingArgs]) error {
	var err error
	if w.syncFn == nil {
		err = errors.New("trending sync callback is not configured")
	} else {
		err = w.syncFn(ctx)
	}
	if w.ready != nil {
		w.once.Do(func() { close(w.ready) })
	}
	return snoozeRateLimit(err)
}

type dailyWorker struct {
	river.WorkerDefaults[dailyArgs]
	generate func(context.Context) (int, error)
	now      func() time.Time
	schedule func(time.Time) (bool, time.Time)
}

func (w *dailyWorker) Work(ctx context.Context, _ *river.Job[dailyArgs]) error {
	now := w.now()
	if w.schedule != nil {
		due, next := w.schedule(now)
		if !due {
			return snoozeUntil(next, now)
		}
	}
	if w.generate == nil {
		return errors.New("daily generation callback is not configured")
	}
	count, err := w.generate(ctx)
	if err != nil || count == 0 {
		return river.JobSnooze(5 * time.Minute)
	}
	if w.schedule == nil {
		return nil
	}
	_, next := w.schedule(w.now())
	return snoozeUntil(next, w.now())
}

type favoritesUserWorker struct {
	river.WorkerDefaults[favoritesUserArgs]
	syncUser func(context.Context, string) error
}

func (w *favoritesUserWorker) Work(ctx context.Context, job *river.Job[favoritesUserArgs]) error {
	if w.syncUser == nil {
		return errors.New("favorites sync callback is not configured")
	}
	return snoozeRateLimit(w.syncUser(ctx, job.Args.UserID))
}

func (w *metadataWorker) Work(ctx context.Context, job *river.Job[metadataArgs]) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-w.ready:
	}
	if w.sync == nil {
		return errors.New("metadata sync callback is not configured")
	}
	err := w.sync(ctx, job.Args.ProjectID)
	var limited *github.RateLimitError
	if errors.As(err, &limited) {
		return river.JobSnooze(max(time.Second, time.Until(limited.RetryAt)))
	}
	return err
}

// ProjectTaskRuntimeOptions wires the existing application services into one
// River client. The services still own project_tasks claiming, leases, and
// business retry state. River only schedules and executes these entry points.
type ProjectTaskRuntimeOptions struct {
	Ready                <-chan struct{}
	InitialTrendingDone  chan struct{}
	MetadataSync         func(context.Context, string) error
	EnqueueMetadata      func(context.Context, int32) (int, error)
	ReadmeSync           func(context.Context) error
	ReadmeRender         func(context.Context) error
	ReadmeInitialize     func(context.Context) error
	DescriptionReconcile func(context.Context) error
	DescriptionBatch     func(context.Context) (int, error)
	SearchReconcile      func(context.Context) error
	SearchBatch          func(context.Context) (int, error)
	MetadataInterval     time.Duration
	MetadataBatchSize    int32
	ReadmeInterval       time.Duration
	DescriptionInterval  time.Duration
	SearchInterval       time.Duration
	DescriptionEnabled   bool
	SearchEnabled        bool
	TrendingSync         func(context.Context) error
	TrendingInterval     time.Duration
	Top100Sync           func(context.Context, bool) error
	Top100Interval       time.Duration
	DailyGenerate        func(context.Context) (int, error)
	DailyNow             func() time.Time
	DailySchedule        func(time.Time) (bool, time.Time)
	FavoriteUserIDs      func(context.Context) ([]string, error)
	FavoriteSyncUser     func(context.Context, string) error
	FavoritesInterval    time.Duration
}

type ProjectTaskRuntime struct {
	db     *sql.DB
	client *river.Client[*sql.Tx]
}

type callbackWorker[T river.JobArgs] struct {
	river.WorkerDefaults[T]
	work func(context.Context) error
}

type readmeSyncWorker struct {
	river.WorkerDefaults[readmeSyncArgs]
	work func(context.Context) error
}

func (w *readmeSyncWorker) Work(ctx context.Context, _ *river.Job[readmeSyncArgs]) error {
	if w.work == nil {
		return nil
	}
	return snoozeRateLimit(w.work(ctx))
}

func (w *callbackWorker[T]) Work(ctx context.Context, _ *river.Job[T]) error {
	if w.work == nil {
		return nil
	}
	return snoozeRateLimit(w.work(ctx))
}

func snoozeRateLimit(err error) error {
	var limited *github.RateLimitError
	if errors.As(err, &limited) {
		return river.JobSnooze(max(time.Second, time.Until(limited.RetryAt)))
	}
	return err
}

func snoozeUntil(next, now time.Time) error {
	return river.JobSnooze(max(time.Second, next.Sub(now)))
}

func NewProjectTaskRuntime(db *sql.DB, opts ProjectTaskRuntimeOptions) (*ProjectTaskRuntime, error) {
	runtime := &ProjectTaskRuntime{db: db}
	workers := river.NewWorkers()
	ready := opts.Ready
	if ready == nil {
		ready = closedChan()
	}
	river.AddWorker(workers, &metadataWorker{ready: ready, sync: opts.MetadataSync})
	enqueueMetadata := opts.EnqueueMetadata
	if enqueueMetadata == nil {
		enqueueMetadata = runtime.EnqueueDue
	}
	if enqueueMetadata != nil {
		batchSize := opts.MetadataBatchSize
		if batchSize < 1 {
			batchSize = 100
		}
		river.AddWorker(workers, &callbackWorker[metadataDispatchArgs]{work: func(ctx context.Context) error {
			_, err := enqueueMetadata(ctx, batchSize)
			return err
		}})
	}
	if opts.ReadmeSync != nil {
		river.AddWorker(workers, &readmeSyncWorker{work: opts.ReadmeSync})
	}
	if opts.ReadmeRender != nil {
		river.AddWorker(workers, &callbackWorker[readmeRenderArgs]{work: opts.ReadmeRender})
	}
	if opts.ReadmeInitialize != nil {
		river.AddWorker(workers, &callbackWorker[readmeInitializeArgs]{work: opts.ReadmeInitialize})
	}
	if opts.DescriptionReconcile != nil && opts.DescriptionEnabled {
		river.AddWorker(workers, &callbackWorker[descriptionReconcileArgs]{work: opts.DescriptionReconcile})
	}
	if opts.DescriptionBatch != nil && opts.DescriptionEnabled {
		river.AddWorker(workers, &callbackWorker[descriptionBatchArgs]{work: func(ctx context.Context) error {
			_, err := opts.DescriptionBatch(ctx)
			return err
		}})
	}
	if opts.SearchReconcile != nil && opts.SearchEnabled {
		river.AddWorker(workers, &callbackWorker[searchReconcileArgs]{work: opts.SearchReconcile})
	}
	if opts.SearchBatch != nil && opts.SearchEnabled {
		river.AddWorker(workers, &callbackWorker[searchBatchArgs]{work: func(ctx context.Context) error {
			_, err := opts.SearchBatch(ctx)
			return err
		}})
	}
	if opts.TrendingSync != nil {
		ready := opts.InitialTrendingDone
		trendingOnce := &stdsync.Once{}
		river.AddWorker(workers, &trendingWorker{ready: ready, once: trendingOnce, syncFn: opts.TrendingSync})
	}
	if opts.Top100Sync != nil {
		river.AddWorker(workers, &callbackWorker[top100Args]{work: func(ctx context.Context) error {
			return opts.Top100Sync(ctx, false)
		}})
	}
	if opts.DailyGenerate != nil {
		now := opts.DailyNow
		if now == nil {
			now = time.Now
		}
		river.AddWorker(workers, &dailyWorker{generate: opts.DailyGenerate, now: now, schedule: opts.DailySchedule})
	}
	if opts.FavoriteUserIDs != nil {
		river.AddWorker(workers, &callbackWorker[favoritesDispatchArgs]{work: func(ctx context.Context) error {
			ids, err := opts.FavoriteUserIDs(ctx)
			if err != nil {
				return err
			}
			return runtime.enqueueFavoriteUsers(ctx, ids)
		}})
	}
	if opts.FavoriteSyncUser != nil {
		river.AddWorker(workers, &favoritesUserWorker{syncUser: opts.FavoriteSyncUser})
	}

	queues := map[string]river.QueueConfig{
		metadataQueue:            {MaxWorkers: 1},
		metadataDispatchKind:     {MaxWorkers: 1},
		readmeSyncKind:           {MaxWorkers: 1},
		readmeRenderKind:         {MaxWorkers: 1},
		readmeInitializeKind:     {MaxWorkers: 1},
		descriptionReconcileKind: {MaxWorkers: 1},
		descriptionBatchKind:     {MaxWorkers: 1},
		searchReconcileKind:      {MaxWorkers: 1},
		searchBatchKind:          {MaxWorkers: 1},
		trendingKind:             {MaxWorkers: 1},
		top100Kind:               {MaxWorkers: 1},
		dailyKind:                {MaxWorkers: 1},
		favoritesDispatchKind:    {MaxWorkers: 1},
		favoritesUserKind:        {MaxWorkers: 4},
	}
	periodicJobs := []*river.PeriodicJob{
		periodic(metadataDispatchKind, opts.MetadataInterval, func() river.JobArgs { return metadataDispatchArgs{} }),
		periodic(readmeSyncKind, opts.ReadmeInterval, func() river.JobArgs { return readmeSyncArgs{} }),
		periodic(readmeRenderKind, opts.ReadmeInterval, func() river.JobArgs { return readmeRenderArgs{} }),
	}
	if opts.DescriptionEnabled {
		periodicJobs = append(periodicJobs,
			periodic(descriptionReconcileKind, 7*24*time.Hour, func() river.JobArgs { return descriptionReconcileArgs{} }),
			periodic(descriptionBatchKind, opts.DescriptionInterval, func() river.JobArgs { return descriptionBatchArgs{} }),
		)
	}
	if opts.SearchEnabled {
		periodicJobs = append(periodicJobs,
			periodic(searchReconcileKind, 24*time.Hour, func() river.JobArgs { return searchReconcileArgs{} }),
			periodic(searchBatchKind, opts.SearchInterval, func() river.JobArgs { return searchBatchArgs{} }),
		)
	}
	if opts.TrendingSync != nil {
		periodicJobs = append(periodicJobs, periodic(trendingKind, opts.TrendingInterval, func() river.JobArgs { return trendingArgs{} }))
	}
	if opts.Top100Sync != nil {
		periodicJobs = append(periodicJobs, periodic(top100Kind, opts.Top100Interval, func() river.JobArgs { return top100Args{} }))
	}
	if opts.DailyGenerate != nil {
		periodicJobs = append(periodicJobs, periodic(dailyKind, 24*time.Hour, func() river.JobArgs { return dailyArgs{} }))
	}
	if opts.FavoriteUserIDs != nil {
		periodicJobs = append(periodicJobs, periodic(favoritesDispatchKind, opts.FavoritesInterval, func() river.JobArgs { return favoritesDispatchArgs{} }))
	}
	client, err := river.NewClient(riverdatabasesql.New(db), &river.Config{
		PollOnly:          true,
		FetchCooldown:     300 * time.Millisecond,
		FetchPollInterval: 300 * time.Millisecond,
		JobTimeout:        30 * time.Minute,
		Queues:            queues,
		Workers:           workers,
		PeriodicJobs:      periodicJobs,
	})
	if err != nil {
		return nil, err
	}
	runtime.client = client
	return runtime, nil
}

func closedChan() <-chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}

func periodic(id string, interval time.Duration, args func() river.JobArgs) *river.PeriodicJob {
	if interval <= 0 {
		interval = time.Minute
	}
	return river.NewPeriodicJob(river.PeriodicInterval(interval), func() (river.JobArgs, *river.InsertOpts) {
		return args(), &river.InsertOpts{Queue: id, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}}}
	}, &river.PeriodicJobOpts{ID: id, RunOnStart: true})
}

func (r *ProjectTaskRuntime) Start(ctx context.Context) error {
	var table sql.NullString
	if err := r.db.QueryRowContext(ctx, "SELECT to_regclass('river_job')::text").Scan(&table); err != nil {
		return fmt.Errorf("check River schema: %w", err)
	}
	if !table.Valid {
		return errors.New("River schema unavailable; run make db-migrate")
	}
	return r.client.Start(ctx)
}

func (r *ProjectTaskRuntime) Stop(ctx context.Context) error { return r.client.StopAndCancel(ctx) }

func (r *ProjectTaskRuntime) enqueueFavoriteUsers(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	opts := &river.InsertOpts{Queue: favoritesUserKind, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
		rivertype.JobStateRetryable, rivertype.JobStateScheduled,
	}}}
	params := make([]river.InsertManyParams, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			params = append(params, river.InsertManyParams{Args: favoritesUserArgs{UserID: id}, InsertOpts: opts})
		}
	}
	if len(params) == 0 {
		return nil
	}
	_, err := r.client.InsertMany(ctx, params)
	return err
}

// Trigger identifies a manually submitted project task. CLI and operator
// commands use this API to enqueue work while the long-running application
// process remains the only component that executes it.
type Trigger string

const (
	TriggerMetadata         Trigger = metadataDispatchKind
	TriggerReadmeSync       Trigger = readmeSyncKind
	TriggerReadmeRender     Trigger = readmeRenderKind
	TriggerReadmeInitialize Trigger = readmeInitializeKind
	TriggerDescription      Trigger = descriptionBatchKind
	TriggerSearch           Trigger = searchBatchKind
)

// EnqueueTrigger inserts one uniquely identifiable River job without starting
// a worker. This is the boundary used by CLI and one-shot operator commands.
func EnqueueTrigger(ctx context.Context, db *sql.DB, trigger Trigger) error {
	var args river.JobArgs
	switch trigger {
	case TriggerMetadata:
		args = metadataDispatchArgs{}
	case TriggerReadmeSync:
		args = readmeSyncArgs{}
	case TriggerReadmeRender:
		args = readmeRenderArgs{}
	case TriggerReadmeInitialize:
		args = readmeInitializeArgs{}
	case TriggerDescription:
		args = descriptionBatchArgs{}
	case TriggerSearch:
		args = searchBatchArgs{}
	default:
		return fmt.Errorf("unknown River trigger %q", trigger)
	}
	client, err := river.NewClient(riverdatabasesql.New(db), &river.Config{
		PollOnly: true,
	})
	if err != nil {
		return err
	}
	_, err = client.Insert(ctx, args, &river.InsertOpts{
		Queue: string(trigger),
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}},
	})
	return err
}

// EnqueueDue inserts one River job for each due metadata task while holding
// the task rows. River's argument uniqueness makes concurrent dispatchers safe.
func (r *ProjectTaskRuntime) EnqueueDue(ctx context.Context, limit int32) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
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
	opts := &river.InsertOpts{Queue: metadataQueue, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: []rivertype.JobState{
		rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
		rivertype.JobStateRetryable, rivertype.JobStateScheduled,
	}}}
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
	results, err := r.client.InsertManyTx(ctx, tx, jobs)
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

func Migrate(ctx context.Context, db *sql.DB) error {
	migrator, err := rivermigrate.New(riverdatabasesql.New(db), nil)
	if err != nil {
		return err
	}
	_, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}
