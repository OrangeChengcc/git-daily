package github

import (
	"sync"
	"time"
)

// Pause is a process-local pause shared by jobs using the same GitHub API
// credentials. Its zero value is ready for use; restarting clears the pause.
type Pause struct {
	mutex sync.RWMutex
	until time.Time
}

func (p *Pause) Until() time.Time {
	p.mutex.RLock()
	defer p.mutex.RUnlock()
	return p.until
}

// Extend never shortens an existing pause. Invalid/past retry times use a
// one-minute fallback so malformed rate-limit responses cannot busy-loop.
func (p *Pause) Extend(until time.Time) {
	now := time.Now()
	if !until.After(now) {
		until = now.Add(time.Minute)
	}
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if until.After(p.until) {
		p.until = until
	}
}
