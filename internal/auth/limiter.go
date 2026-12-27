package auth

import (
	"sync"
	"time"
)

const (
	limiterWindow   = 15 * time.Minute
	maxIPAttempts   = 20
	maxPairFailures = 5
	maxUserFailures = 100
	maxLimiterKeys  = 10000
)

type window struct {
	start time.Time
	count int
}

// counter keeps one fixed window of the given length per key, in at most
// maxLimiterKeys keys. Its owner serializes access.
type counter struct {
	now    func() time.Time
	length time.Duration
	m      map[string]*window
}

func newCounter(now func() time.Time, length time.Duration) counter {
	return counter{now: now, length: length, m: map[string]*window{}}
}

// allow counts one event for key and reports whether it is within limit;
// otherwise it returns the time until the window resets.
func (c *counter) allow(key string, limit int) (bool, time.Duration) {
	w := c.touch(key)
	w.count++
	if w.count > limit {
		return false, c.remaining(w)
	}
	return true, 0
}

// reached reports whether key has counted limit events in its window, without
// counting one.
func (c *counter) reached(key string, limit int) (bool, time.Duration) {
	w, ok := c.m[key]
	if !ok || c.expired(w) || w.count < limit {
		return false, 0
	}
	return true, c.remaining(w)
}

func (c *counter) expired(w *window) bool { return !c.now().Before(w.start.Add(c.length)) }

func (c *counter) remaining(w *window) time.Duration {
	return max(w.start.Add(c.length).Sub(c.now()), 0)
}

// touch returns the live window for key, starting a new one when the old one
// ended. A full map drops the ended windows first, then the one with the lowest
// count, and of equal counts the oldest.
func (c *counter) touch(key string) *window {
	if w, ok := c.m[key]; ok && !c.expired(w) {
		return w
	}
	delete(c.m, key)
	if len(c.m) >= maxLimiterKeys {
		for k, w := range c.m {
			if c.expired(w) {
				delete(c.m, k)
			}
		}
	}
	if len(c.m) >= maxLimiterKeys {
		var victim string
		var low *window
		for k, w := range c.m {
			if low == nil || w.count < low.count || (w.count == low.count && w.start.Before(low.start)) {
				victim, low = k, w
			}
		}
		delete(c.m, victim)
	}
	w := &window{start: c.now()}
	c.m[key] = w
	return w
}

// Limiter keeps fixed 15-minute login windows in memory: 20 attempts per
// client address, 5 failures per address and canonical username together, and
// 100 failures per username.
type Limiter struct {
	mu    sync.Mutex
	ips   counter
	pairs counter
	names counter
}

// NewLimiter returns an empty limiter reading time from now.
func NewLimiter(now func() time.Time) *Limiter {
	return &Limiter{ips: newCounter(now, limiterWindow), pairs: newCounter(now, limiterWindow), names: newCounter(now, limiterWindow)}
}

// pairKey has the name after its last space: a username holds none.
func pairKey(address, name string) string { return address + " " + name }

// Attempt counts one login attempt from address for name, before the password
// is checked, and reports whether it may go on; otherwise it returns the time
// until the window resets. An empty name counts for the address only.
func (l *Limiter) Attempt(address, name string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if ok, retry := l.ips.allow(address, maxIPAttempts); !ok || name == "" {
		return ok, retry
	}
	pair := pairKey(address, name)
	if blocked, retry := l.pairs.reached(pair, maxPairFailures); blocked {
		return false, retry
	}
	if blocked, retry := l.names.reached(name, maxUserFailures); blocked {
		return false, retry
	}
	l.pairs.touch(pair).count++
	l.names.touch(name).count++
	return true, 0
}

// Succeeded takes back what Attempt counted for a login that succeeded: the
// failures of address and name together, and one attempt for name.
func (l *Limiter) Succeeded(address, name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.pairs.m, pairKey(address, name))
	if w, ok := l.names.m[name]; ok && !l.names.expired(w) && w.count > 0 {
		w.count--
	}
}
