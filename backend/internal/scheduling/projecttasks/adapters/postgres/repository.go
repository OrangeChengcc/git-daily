package postgres

import (
	"context"
	"fmt"
	taskcontracts "gitdaily/api/internal/scheduling/projecttasks/contracts"
	"strings"
	"time"

	"gorm.io/gorm"
)

type Repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

// NewStore binds the task port to one database handle for dependency injection.
func NewStore(db *gorm.DB) taskcontracts.Store { return NewRepository(db) }

func (r *Repository) Claim(ctx context.Context, kind taskcontracts.Kind, at time.Time, limit int32, initialOnly bool) ([]taskcontracts.Claim, error) {
	return r.claim(ctx, kind, at, limit, initialOnly, "")
}

func (r *Repository) ClaimProject(ctx context.Context, kind taskcontracts.Kind, at time.Time, projectID string) ([]taskcontracts.Claim, error) {
	if projectID == "" {
		return nil, fmt.Errorf("project ID required")
	}
	return r.claim(ctx, kind, at, 1, false, projectID)
}

func (r *Repository) claim(ctx context.Context, kind taskcontracts.Kind, at time.Time, limit int32, initialOnly bool, projectID string) ([]taskcontracts.Claim, error) {
	if !taskcontracts.ValidKind(kind) || limit < 1 {
		return nil, fmt.Errorf("invalid project task claim")
	}
	// Leases outlive the longest batch deadline (README: 30 minutes). A graceful
	// stop releases unused leases immediately; crashes are recovered at expiry.
	const q = `WITH due AS (
 SELECT t.project_id FROM project_tasks t JOIN projects p ON p.id=t.project_id
 WHERE t.task_type=? AND ((t.status <> 'processing' AND t.next_run_at <= ?)
 OR (t.status='processing' AND t.lease_until <= now()))
 AND (? = '' OR t.project_id = ?)
 AND (NOT ? OR (t.last_succeeded_at IS NULL AND t.failure_count=0))
 AND (t.task_type = 'metadata' OR p.visibility = 'public')
 AND (t.task_type <> 'description' OR p.synced_at IS NOT NULL)
 AND (t.task_type <> 'search' OR (NOT p.archived AND NOT p.disabled))
 ORDER BY (t.last_attempted_at IS NULL AND t.failure_count=0) DESC,t.next_run_at NULLS LAST,t.project_id
 FOR UPDATE OF t SKIP LOCKED LIMIT ?
 ) UPDATE project_tasks t SET status='processing', next_run_at=NULL,
 lease_until=now()+interval '35 minutes', claim_token=t.claim_token+1,
 claimed_seq=t.requested_seq,last_attempted_at=now(),updated_at=now()
 FROM due WHERE t.project_id=due.project_id AND t.task_type=?
 RETURNING t.project_id,t.task_type,t.claim_token,t.claimed_seq,t.failure_count`
	var rows []claimRow
	if err := r.db.WithContext(ctx).Raw(q, kind, at, projectID, projectID, initialOnly, limit, kind).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]taskcontracts.Claim, len(rows))
	for i, v := range rows {
		out[i] = taskcontracts.Claim{ProjectID: v.ProjectID, Kind: taskcontracts.Kind(v.TaskType), Token: v.ClaimToken, RequestedSeq: v.ClaimedSeq, FailureCount: v.FailureCount}
	}
	return out, nil
}

// Lock must run in the same transaction as publishing the business result.
func (r *Repository) Lock(ctx context.Context, c taskcontracts.Claim) (bool, error) {
	var row claimRow
	result := r.db.WithContext(ctx).Raw(`SELECT project_id FROM project_tasks
 WHERE project_id=? AND task_type=? AND status='processing' AND claim_token=?
 AND lease_until>now() FOR UPDATE`, c.ProjectID, c.Kind, c.Token).Scan(&row)
	return result.RowsAffected > 0, result.Error
}

func (r *Repository) Complete(ctx context.Context, c taskcontracts.Claim, out taskcontracts.Completion) error {
	if out.CheckedAt.IsZero() {
		out.CheckedAt = time.Now()
	}
	if out.Status == "" {
		out.Status = "ready"
	}
	// A newer request survives completion. This also protects against content
	// changes that arrived while an upstream API request was in flight.
	return r.db.WithContext(ctx).Exec(`UPDATE project_tasks SET
 status=CASE WHEN requested_seq>claimed_seq THEN 'pending' ELSE ? END,
 next_run_at=CASE WHEN requested_seq>claimed_seq THEN COALESCE(next_run_at,now()) ELSE ? END,
	last_attempted_at=?,last_succeeded_at=?,failure_count=0,last_error=NULL,last_result=?,input_hash=COALESCE(?,input_hash),lease_until=NULL,updated_at=now()
 WHERE project_id=? AND task_type=? AND status='processing' AND claim_token=? AND lease_until>now()`,
		out.Status, out.NextRunAt, out.CheckedAt, out.CheckedAt, out.Result, out.InputHash, c.ProjectID, c.Kind, c.Token).Error
}

// CompleteExternal records full metadata obtained by an import/Trending path.
// Callers already hold the Catalog metadata lock. Invalidate any prior lease.
func (r *Repository) CompleteExternal(ctx context.Context, id string, kind taskcontracts.Kind, checked time.Time, next time.Time) error {
	return r.db.WithContext(ctx).Exec(`UPDATE project_tasks SET status='ready',next_run_at=?,
 last_attempted_at=?,last_succeeded_at=?,failure_count=0,last_error=NULL,
 last_result='ready',lease_until=NULL,claim_token=claim_token+1,updated_at=now()
 WHERE project_id=? AND task_type=?`, next, checked, checked, id, kind).Error
}

func (r *Repository) Fail(ctx context.Context, c taskcontracts.Claim, next time.Time, reason string) error {
	message := []rune(reason)
	if len(message) > 1000 {
		message = message[:1000]
	}
	return r.db.WithContext(ctx).Exec(`UPDATE project_tasks SET
 status=CASE WHEN requested_seq>claimed_seq THEN 'pending' ELSE 'failed' END,
 next_run_at=CASE WHEN requested_seq>claimed_seq THEN LEAST(COALESCE(next_run_at,now()),?) ELSE ? END,
 failure_count=failure_count+1,last_error=?,lease_until=NULL,updated_at=now()
 WHERE project_id=? AND task_type=? AND status='processing' AND claim_token=? AND lease_until>now()`, next, next, string(message), c.ProjectID, c.Kind, c.Token).Error
}

func (r *Repository) Release(ctx context.Context, claims []taskcontracts.Claim) error {
	if len(claims) == 0 {
		return nil
	}
	placeholders := make([]string, len(claims))
	args := make([]any, 0, len(claims)*3)
	for i, c := range claims {
		base := i*3 + 1
		placeholders[i] = fmt.Sprintf("($%d::text,$%d::text,$%d::bigint)", base, base+1, base+2)
		args = append(args, c.ProjectID, c.Kind, c.Token)
	}
	query := `UPDATE project_tasks AS t SET status='pending',next_run_at=COALESCE(t.next_run_at,now()),
 lease_until=NULL,updated_at=now() FROM (VALUES ` + strings.Join(placeholders, ",") + `)
 AS c(project_id,task_type,claim_token) WHERE t.project_id=c.project_id AND t.task_type=c.task_type
 AND t.status='processing' AND t.claim_token=c.claim_token`
	return r.db.WithContext(ctx).Exec(query, args...).Error
}

func (r *Repository) Request(ctx context.Context, id string, kind taskcontracts.Kind) error {
	if !taskcontracts.ValidKind(kind) {
		return fmt.Errorf("unknown project task type %q", kind)
	}
	return r.db.WithContext(ctx).Exec(`SELECT request_project_task(?, ?, now())`, id, kind).Error
}

// RequestRefresh bypasses the nonempty-description guard for the periodic
// input-hash reconciler. It never overwrites the description itself.
func (r *Repository) RequestRefresh(ctx context.Context, id string, kind taskcontracts.Kind) error {
	if !taskcontracts.ValidKind(kind) {
		return fmt.Errorf("unknown project task type %q", kind)
	}
	return r.db.WithContext(ctx).Exec(`UPDATE project_tasks SET
 status=CASE WHEN status='processing' THEN 'processing' ELSE 'pending' END,
 next_run_at=LEAST(COALESCE(next_run_at,now()),now()),requested_seq=requested_seq+1,updated_at=now()
 WHERE project_id=? AND task_type=?`, id, kind).Error
}

func (r *Repository) List(ctx context.Context, id string) ([]taskcontracts.Task, error) {
	var rows []taskRow
	q := r.db.WithContext(ctx).Table("project_tasks").Order("project_id, task_type")
	if id != "" {
		q = q.Where("project_id=?", id)
	}
	if err := q.Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]taskcontracts.Task, len(rows))
	for i, v := range rows {
		out[i] = taskcontracts.Task{ProjectID: v.ProjectID,
			Kind:            taskcontracts.Kind(v.TaskType),
			Status:          v.Status,
			NextRunAt:       v.NextRunAt,
			LastAttemptedAt: v.LastAttemptedAt,
			LastSucceededAt: v.LastSucceededAt,
			FailureCount:    v.FailureCount,
			LastError:       v.LastError,
			LastResult:      v.LastResult,
			LeaseUntil:      v.LeaseUntil,
			InputHash:       v.InputHash,
		}
	}
	return out, nil
}

func (r *Repository) IsCurrent(ctx context.Context, c taskcontracts.Claim) (bool, error) {
	var current bool
	err := r.db.WithContext(ctx).Raw("SELECT requested_seq=? FROM project_tasks WHERE project_id=? AND task_type=?", c.RequestedSeq, c.ProjectID, c.Kind).Row().Scan(&current)
	return current, err
}
