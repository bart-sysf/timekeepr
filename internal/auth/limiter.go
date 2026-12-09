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

// Limiter keeps fixed 15-minute login windows in memory: 20 attempts per
// client IP and 5 failures per canonical username.
type Limiter struct {
	mu    sync.Mutex
	now   func() time.Time
	ips   map[string]*window
	names map[string]*window
}

// NewLimiter returns an empty limiter reading time from now.
func NewLimiter(now func() time.Time) *Limiter {
	return &Limiter{now: now, ips: map[string]*window{}, names: map[string]*window{}}
}

// AllowAttempt counts one login attempt from ip and reports whether it is
// within the limit; otherwise it returns the time until the window resets.
func (l *Limiter) AllowAttempt(ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.touch(l.ips, ip)
	w.count++
	if w.count > maxIPAttempts {
		return false, l.remaining(w)
	}
	return true, 0
}

// UsernameBlocked reports whether name has used up its failures.
func (l *Limiter) UsernameBlocked(name string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	w, ok := l.names[name]
	if !ok || l.expired(w) {
		return false, 0
	}
	if w.count >= maxUserFailures {
		return true, l.remaining(w)
	}
	return false, 0
}

// RecordFailure counts one failed attempt for name.
func (l *Limiter) RecordFailure(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.touch(l.names, name).count++
}

// Reset clears the failures of name after a successful login.
func (l *Limiter) Reset(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.names, name)
}

func (l *Limiter) expired(w *window) bool { return !l.now().Before(w.start.Add(limiterWindow)) }

func (l *Limiter) remaining(w *window) time.Duration {
	return max(w.start.Add(limiterWindow).Sub(l.now()), 0)
}

// touch returns the live window for key, starting a new one when the old one
// ended. It keeps each map within maxLimiterKeys.
func (l *Limiter) touch(m map[string]*window, key string) *window {
	if w, ok := m[key]; ok && !l.expired(w) {
		return w
	}
	delete(m, key)
	if len(m) >= maxLimiterKeys {
		for k, w := range m {
			if l.expired(w) {
				delete(m, k)
			}
		}
	}
	if len(m) >= maxLimiterKeys {
		var oldest string
		var at time.Time
		for k, w := range m {
			if oldest == "" || w.start.Before(at) {
				oldest, at = k, w.start
			}
		}
		delete(m, oldest)
	}
	w := &window{start: l.now()}
	m[key] = w
	return w
}
