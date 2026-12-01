package github

import "time"

// SyncPause coordinates jobs within a process, independently of task storage.
type SyncPause interface {
	Until() time.Time
	Extend(time.Time)
}
