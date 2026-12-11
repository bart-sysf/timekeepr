package auth

import (
	"strconv"
	"testing"
	"time"
)

func TestTokenLimiterRequests(t *testing.T) {
	c := newClock()
	l := NewTokenLimiter(c.now)
	for i := range 300 {
		if ok, _ := l.AllowRequest("tok-a"); !ok {
			t.Fatalf("request %d refused", i+1)
		}
	}
	if ok, retry := l.AllowRequest("tok-a"); ok || retry != time.Minute {
		t.Fatalf("request 301: %t %s, want refused for 1m", ok, retry)
	}
	c.advance(10 * time.Second)
	if ok, retry := l.AllowRequest("tok-a"); ok || retry != 50*time.Second {
		t.Fatalf("after 10 s: %t %s, want refused for 50s", ok, retry)
	}
	if ok, _ := l.AllowRequest("tok-b"); !ok {
		t.Fatal("another token is refused")
	}
	c.advance(50 * time.Second)
	if ok, _ := l.AllowRequest("tok-a"); !ok {
		t.Fatal("a new window refuses")
	}
}

func TestTokenLimiterFailures(t *testing.T) {
	c := newClock()
	l := NewTokenLimiter(c.now)
	for range 59 {
		l.RecordFailure("203.0.113.5")
	}
	if blocked, _ := l.FailureBlocked("203.0.113.5"); blocked {
		t.Fatal("blocked after 59 failures")
	}
	l.RecordFailure("203.0.113.5")
	if blocked, retry := l.FailureBlocked("203.0.113.5"); !blocked || retry != time.Minute {
		t.Fatalf("after 60 failures: %t %s", blocked, retry)
	}
	if blocked, _ := l.FailureBlocked("198.51.100.7"); blocked {
		t.Fatal("another address is blocked")
	}
	c.advance(time.Minute)
	if blocked, _ := l.FailureBlocked("203.0.113.5"); blocked {
		t.Fatal("still blocked in a new window")
	}
}

func TestTokenLimiterBoundsItsMaps(t *testing.T) {
	c := newClock()
	l := NewTokenLimiter(c.now)
	for i := range maxLimiterKeys + 500 {
		l.RecordFailure(strconv.Itoa(i))
		l.AllowRequest(strconv.Itoa(i))
		c.advance(time.Microsecond)
	}
	if len(l.failures.m) > maxLimiterKeys || len(l.tokens.m) > maxLimiterKeys {
		t.Fatalf("%d failures, %d tokens", len(l.failures.m), len(l.tokens.m))
	}
}
