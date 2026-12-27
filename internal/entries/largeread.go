package entries

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	maxLargeReads      = 2
	maxTokenLargeReads = 1
	largeReadWait      = 10 * time.Second
)

// ErrBusy means that no place for a large read came free in time.
var ErrBusy = errors.New("entries: too many large reads")

// largeReads holds the places. Its zero value is ready to use: the first
// LargeRead makes the channels, with the two maximums as their capacity.
type largeReads struct {
	once       sync.Once
	all, token chan struct{}
}

// LargeRead waits for a place for a read that loads many entries. Over REST the
// caller keeps the place until the whole answer is written, over MCP until the
// tool has its result. Then it calls release, also after an error or a crash.
func (s *Service) LargeRead(ctx context.Context, byToken bool) (release func(), err error) {
	l := &s.large
	l.once.Do(func() {
		l.all = make(chan struct{}, maxLargeReads)
		l.token = make(chan struct{}, maxTokenLargeReads)
	})
	wait := s.LargeReadWait
	if wait == 0 {
		wait = largeReadWait
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()

	var held []chan struct{}
	give := func() {
		for _, c := range held {
			<-c
		}
	}
	places := []chan struct{}{l.all}
	if byToken {
		// The token place first, so that waiting tokens hold no shared place.
		places = []chan struct{}{l.token, l.all}
	}
	for _, c := range places {
		select {
		case c <- struct{}{}:
			held = append(held, c)
		case <-ctx.Done():
			give()
			return nil, ErrBusy
		}
	}
	return sync.OnceFunc(give), nil
}
