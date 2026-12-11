package auth

import (
	"sync"
	"time"
)

const (
	limiterWindow   = 15 * time.Minute
	maxIPAttempts   = 20
	maxUserFailures = 5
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
// ended. A full map drops the ended windows first, then the oldest one.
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
		var oldest string
		var at time.Time
		for k, w := range c.m {
			if oldest == "" || w.start.Before(at) {
				oldest, at = k, w.start
			}
		}
		delete(c.m, oldest)
	}
	w := &window{start: c.now()}
	c.m[key] = w
	return w
}

// Limiter keeps fixed 15-minute login windows in memory: 20 attempts per
// client IP and 5 failures per canonical username.
type Limiter struct {
	mu    sync.Mutex
	ips   counter
	names counter
}

// NewLimiter returns an empty limiter reading time from now.
func NewLimiter(now func() time.Time) *Limiter {
	return &Limiter{ips: newCounter(now, limiterWindow), names: newCounter(now, limiterWindow)}
}

// AllowAttempt counts one login attempt from ip and reports whether it is
// within the limit; otherwise it returns the time until the window resets.
func (l *Limiter) AllowAttempt(ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ips.allow(ip, maxIPAttempts)
}

// UsernameBlocked reports whether name has used up its failures.
func (l *Limiter) UsernameBlocked(name string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.names.reached(name, maxUserFailures)
}

// RecordFailure counts one failed attempt for name.
func (l *Limiter) RecordFailure(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.names.touch(name).count++
}

// Reset clears the failures of name after a successful login.
func (l *Limiter) Reset(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.names.m, name)
}
