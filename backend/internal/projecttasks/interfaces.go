package projecttasks

import "context"

// Releaser returns work claimed in a batch but not attempted (shutdown, limit,
// or an earlier error). Completed claims are unaffected by the release.
type Releaser interface {
	Release(context.Context, []Claim) error
}
