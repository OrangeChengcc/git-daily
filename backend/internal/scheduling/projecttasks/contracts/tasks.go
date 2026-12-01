// Package contracts publishes the project task scheduler's language: task
// kinds, lease claims, completions, the shared retry policy, and the port a
// task store implements.
package contracts

import (
	"context"
	"errors"
	"time"
)

type Kind string

const (
	Metadata    Kind = "metadata"
	Readme      Kind = "readme"
	Description Kind = "description"
	Search      Kind = "search"
)

func ValidKind(k Kind) bool { return k == Metadata || k == Readme || k == Description || k == Search }

// Claim is a fenced lease, not a content or model version.
type Claim struct {
	ProjectID    string
	Kind         Kind
	Token        int64
	RequestedSeq int64
	FailureCount int32
}

type Task struct {
	ProjectID       string
	Kind            Kind
	Status          string
	NextRunAt       *time.Time
	LastAttemptedAt *time.Time
	LastSucceededAt *time.Time
	FailureCount    int32
	LastError       string
	LastResult      string
	LeaseUntil      *time.Time
	InputHash       string
}

type Completion struct {
	CheckedAt time.Time
	Status    string
	Result    string
	NextRunAt *time.Time
	InputHash *string
}

// RetryDelay is shared by all project work; per-provider cadence is deliberate.
func RetryDelay(kind Kind, failures int32) time.Duration {
	if kind == Metadata || kind == Readme {
		if failures <= 2 {
			return time.Hour
		}
		return 6 * time.Hour
	}
	failures = max(1, min(failures, 6))
	return time.Duration(1<<(failures-1)) * time.Minute
}

// Releaser returns work claimed in a batch but not attempted (shutdown, limit,
// or an earlier error). Completed claims are unaffected by the release.
type Releaser interface {
	Release(context.Context, []Claim) error
}

// ReleaseAfterError returns leases when loading a claimed batch fails before
// the business service can take ownership, including on context cancellation.
func ReleaseAfterError(ctx context.Context, store Releaser, claims []Claim, cause error) error {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return errors.Join(cause, store.Release(releaseCtx, claims))
}

// Store is the task-state port. An implementation is bound to one database
// handle so callers can keep task state and business writes in one transaction.
type Store interface {
	Claim(context.Context, Kind, time.Time, int32, bool) ([]Claim, error)
	ClaimProject(context.Context, Kind, time.Time, string) ([]Claim, error)
	Lock(context.Context, Claim) (bool, error)
	Complete(context.Context, Claim, Completion) error
	CompleteExternal(context.Context, string, Kind, time.Time, time.Time) error
	Fail(context.Context, Claim, time.Time, string) error
	Release(context.Context, []Claim) error
	Request(context.Context, string, Kind) error
	RequestRefresh(context.Context, string, Kind) error
	IsCurrent(context.Context, Claim) (bool, error)
}
