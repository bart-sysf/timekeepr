package mcpserver

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestLargeReadTools(t *testing.T) {
	e := newEnv(t, "")
	e.svc.LargeReadWait = 10 * time.Millisecond
	s := e.connect(e.agent)
	tools := map[string]args{
		"get_summary":          {"date_from": "2020-12-01", "date_to": "2020-12-31"},
		"get_unprocessed_work": {},
	}
	var releases []func()
	for range 2 {
		release, err := e.svc.LargeRead(context.Background(), false)
		e.must(err)
		releases = append(releases, release)
	}
	for tool, in := range tools {
		e.fails(s, tool, in, "rate_limited", "")
		if got := text(e.raw(s, tool, in)); !strings.Contains(got, "Too many reports or exports at the same time. Try again later.") {
			t.Errorf("%s: %s", tool, got)
		}
	}
	for _, release := range releases {
		release()
	}
	for tool, in := range tools {
		e.call(s, tool, in)
	}
	// Each tool gave its places back.
	for _, byToken := range []bool{true, false} {
		release, err := e.svc.LargeRead(context.Background(), byToken)
		e.must(err)
		defer release()
	}
}
