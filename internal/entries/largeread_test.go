package entries

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestLargeReadPlaces(t *testing.T) {
	s := &Service{LargeReadWait: 10 * time.Millisecond}
	ctx := context.Background()
	take := func(byToken bool) func() {
		t.Helper()
		release, err := s.LargeRead(ctx, byToken)
		if err != nil {
			t.Fatalf("byToken %v: %v", byToken, err)
		}
		return release
	}
	busy := func(byToken bool) {
		t.Helper()
		if _, err := s.LargeRead(ctx, byToken); !errors.Is(err, ErrBusy) {
			t.Fatalf("byToken %v: got %v, want busy", byToken, err)
		}
	}

	first, second := take(false), take(false)
	busy(false)
	// A token that waits in vain for the second place keeps none for tokens.
	busy(true)
	first()
	first() // a second release changes nothing
	token := take(true)
	busy(false)
	second()
	// Tokens have one place; a session still gets the other.
	busy(true)
	session := take(false)
	token()
	session()
	take(true)()
}

func TestLargeReadEndsWithTheRequest(t *testing.T) {
	s := &Service{}
	for range maxLargeReads {
		release, err := s.LargeRead(context.Background(), false)
		if err != nil {
			t.Fatal(err)
		}
		defer release()
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.LargeRead(ctx, false); !errors.Is(err, ErrBusy) {
		t.Fatalf("got %v", err)
	}
}
