package github

import (
	"sync"
	"testing"
	"time"
)

func TestPauseConcurrentUpdatesKeepLatestDeadline(t *testing.T) {
	pause := &Pause{}
	if !pause.Until().IsZero() {
		t.Fatal("new process pause must start empty")
	}
	base := time.Now().Add(time.Hour)
	var workers sync.WaitGroup
	for i := range 100 {
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			pause.Extend(base.Add(time.Duration(i) * time.Second))
			_ = pause.Until()
		}(i)
	}
	workers.Wait()
	expected := base.Add(99 * time.Second)
	if !pause.Until().Equal(expected) {
		t.Fatal("concurrent updates shortened pause", pause.Until())
	}
	pause.Extend(time.Time{})
	if !pause.Until().Equal(expected) {
		t.Fatal("fallback shortened an existing pause")
	}
	fresh := &Pause{}
	if !fresh.Until().IsZero() {
		t.Fatal("pause leaked into a fresh instance")
	}
	fresh.Extend(time.Now().Add(-time.Minute))
	if !fresh.Until().After(time.Now().Add(50 * time.Second)) {
		t.Fatal("missing retry time must pause briefly")
	}
}
