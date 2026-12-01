package recordvisit

import (
	"context"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"gitdaily/api/internal/contexts/statistics/application/getstatistics"
)

var ErrInvalidVisitID = errors.New("invalid visit ID")

// RetryableWriteError means the storage adapter knows the write did not commit,
// so a previously acquired visit claim can safely be released.
type RetryableWriteError struct{ Err error }

func (e *RetryableWriteError) Error() string { return e.Err.Error() }
func (e *RetryableWriteError) Unwrap() error { return e.Err }

type VisitClaim struct {
	Key   string
	Owner string
}

type Store interface {
	IncrementVisit(context.Context) error
}

type VisitDeduplicator interface {
	Acquire(context.Context, string) (VisitClaim, bool, error)
	Release(context.Context, VisitClaim) error
}

type TotalsReader interface {
	Execute(context.Context) (getstatistics.Totals, error)
	// Refresh bypasses the cached snapshot so a committed visit is visible to
	// its own writer and replaces the stale public snapshot.
	Refresh(context.Context) (getstatistics.Totals, error)
}

type UseCase struct {
	store        Store
	deduplicator VisitDeduplicator
	totals       TotalsReader
}

func New(store Store, deduplicator VisitDeduplicator, totals TotalsReader) *UseCase {
	return &UseCase{store: store, deduplicator: deduplicator, totals: totals}
}

func (u *UseCase) Execute(ctx context.Context, id string) (getstatistics.Totals, error) {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return getstatistics.Totals{}, ErrInvalidVisitID
	}
	if decoded, err := hex.DecodeString(strings.ReplaceAll(id, "-", "")); err != nil || len(decoded) != 16 {
		return getstatistics.Totals{}, ErrInvalidVisitID
	}
	claim, accepted, err := u.deduplicator.Acquire(ctx, id)
	if err != nil {
		return getstatistics.Totals{}, err
	}
	if !accepted {
		return u.totals.Execute(ctx)
	}
	if err := u.store.IncrementVisit(ctx); err != nil {
		var retryable *RetryableWriteError
		if errors.As(err, &retryable) {
			cleanupCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_ = u.deduplicator.Release(cleanupCtx, claim)
		}
		return getstatistics.Totals{}, err
	}
	// The increment succeeded, so a failure while reading totals must retain the
	// claim and avoid counting the same visit again on an ambiguous retry.
	return u.totals.Refresh(ctx)
}
