package projecttasks

import (
	"context"
	"errors"
	"time"
)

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

// ReleaseAfterError returns leases when loading a claimed batch fails before
// the business service can take ownership, including on context cancellation.
func ReleaseAfterError(ctx context.Context, store Releaser, claims []Claim, cause error) error {
	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	return errors.Join(cause, store.Release(releaseCtx, claims))
}
