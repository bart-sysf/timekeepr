package auth

import (
	"sync"
	"time"
)

const (
	tokenWindow        = time.Minute
	maxTokenRequests   = 300
	maxTokenFailuresIP = 60
)

// TokenLimiter keeps fixed one-minute windows in memory: 300 requests per API
// token and 60 failed token checks per client address.
type TokenLimiter struct {
	mu       sync.Mutex
	tokens   counter
	failures counter
}

// NewTokenLimiter returns an empty limiter reading time from now.
func NewTokenLimiter(now func() time.Time) *TokenLimiter {
	return &TokenLimiter{tokens: newCounter(now, tokenWindow), failures: newCounter(now, tokenWindow)}
}

// AllowRequest counts one request of a token and reports whether it is within
// the limit; otherwise it returns the time until the window resets.
func (l *TokenLimiter) AllowRequest(tokenID string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tokens.allow(tokenID, maxTokenRequests)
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
