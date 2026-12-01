package userlock

import (
	"context"
	"sync"

	"golang.org/x/sync/semaphore"
)

type Locker struct {
	mu    sync.Mutex
	users map[string]*operation
}

type operation struct {
	gate *semaphore.Weighted
	refs int
}

// Lock serializes one user's upstream write and local update without blocking
// other users. Cancelled waiters release their map entry.
func (l *Locker) Lock(ctx context.Context, userID string) (func(), error) {
	l.mu.Lock()
	if l.users == nil {
		l.users = make(map[string]*operation)
	}
	op := l.users[userID]
	if op == nil {
		op = &operation{gate: semaphore.NewWeighted(1)}
		l.users[userID] = op
	}
	op.refs++
	l.mu.Unlock()
	releaseRef := func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		op.refs--
		if op.refs == 0 {
			delete(l.users, userID)
		}
	}
	if err := op.gate.Acquire(ctx, 1); err != nil {
		releaseRef()
		return nil, err
	}
	return func() { op.gate.Release(1); releaseRef() }, nil
}
