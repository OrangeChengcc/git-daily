package projecttasks

import "time"

type claimRow struct {
	ProjectID    string
	TaskType     string
	ClaimToken   int64
	ClaimedSeq   int64
	FailureCount int32
}

type taskRow struct {
	ProjectID       string
	TaskType        string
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
