// Package projecttasks owns the durable scheduling state of project work.
package projecttasks

import "time"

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
