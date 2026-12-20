package access

import (
	"sync"
	"time"
)

const (
	maxFailures   = 10
	failureWindow = 15 * time.Minute
)

// Throttle stops guessing: after ten wrong passwords from
// one address, further ones wait until the window has passed. It lives
// in memory because the service is one process; a restart forgets it.
type Throttle struct {
	mu      sync.Mutex
	fails   map[string][]time.Time
	cleaned time.Time
}

func (t *Throttle) recent(key string, now time.Time) []time.Time {
	list := t.fails[key]
	for len(list) > 0 && now.Sub(list[0]) >= failureWindow {
		list = list[1:]
	}
	return list
}

// Blocked reports whether key has to wait.
func (t *Throttle) Blocked(key string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.recent(key, now)) >= maxFailures
}

// Failed notes a wrong password. Once a minute it drops keys whose window has
// passed; on every call, many addresses would make it slower and slower.
func (t *Throttle) Failed(key string, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.fails == nil {
		t.fails = map[string][]time.Time{}
	}
	if now.Sub(t.cleaned) >= time.Minute {
		t.cleaned = now
		for k := range t.fails {
			if len(t.recent(k, now)) == 0 {
				delete(t.fails, k)
			}
		}
	}
	t.fails[key] = append(t.recent(key, now), now)
}

// Succeeded forgets the failures of key.
func (t *Throttle) Succeeded(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.fails, key)
}
