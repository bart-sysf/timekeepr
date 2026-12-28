package auth

import (
	"sync"
	"time"
)

const (
	tokenWindow        = time.Minute
	maxTokenRequests   = 300
	maxTokenFailuresIP = 60
	maxTokenConcurrent = 8
	maxAllConcurrent   = 32
)

// TokenLimiter keeps fixed one-minute windows in memory: 300 requests per API
// token and 60 failed token checks per client address. It also counts the
// requests that run at the same time: 8 per token and 32 for all tokens.
type TokenLimiter struct {
	mu       sync.Mutex
	tokens   counter
	failures counter
	running  map[string]int // requests running now, per token
	total    int
}

// NewTokenLimiter returns an empty limiter reading time from now.
func NewTokenLimiter(now func() time.Time) *TokenLimiter {
	return &TokenLimiter{tokens: newCounter(now, tokenWindow), failures: newCounter(now, tokenWindow), running: map[string]int{}}
}

// AllowRequest counts one request of a token and reports whether it is within
// the limit; otherwise it returns the time until the window resets.
func (l *TokenLimiter) AllowRequest(tokenID string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tokens.allow(tokenID, maxTokenRequests)
}

// Acquire takes a place for one running request of a token. The caller calls
// release when the request ends; only the first call counts.
func (l *TokenLimiter) Acquire(tokenID string) (release func(), ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.total >= maxAllConcurrent || l.running[tokenID] >= maxTokenConcurrent {
		return nil, false
	}
	l.running[tokenID]++
	l.total++
	return sync.OnceFunc(func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.total--
		if l.running[tokenID]--; l.running[tokenID] == 0 {
			delete(l.running, tokenID)
		}
	}), true
}

// FailureBlocked reports whether ip has used up its failed token checks.
func (l *TokenLimiter) FailureBlocked(ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.failures.reached(ip, maxTokenFailuresIP)
}

// RecordFailure counts one rejected token from ip.
func (l *TokenLimiter) RecordFailure(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures.touch(ip).count++
}
