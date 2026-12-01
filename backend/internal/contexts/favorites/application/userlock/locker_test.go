package userlock

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWaitCanBeCanceled(t *testing.T) {
	var locker Locker
	unlock, err := locker.Lock(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := locker.Lock(ctx, "alice")
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("canceled waiter remained blocked")
	}
	unlock()
	if len(locker.users) != 0 {
		t.Fatal("canceled waiter retained lock entry")
	}
}

func TestDifferentUsersAreIndependent(t *testing.T) {
	var locker Locker
	unlock, err := locker.Lock(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	unlockBob, err := locker.Lock(ctx, "bob")
	if err != nil {
		t.Fatal("different users were serialized", err)
	}
	unlockBob()
}
