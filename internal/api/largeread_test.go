package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const msgBusy = "Too many reports or exports at the same time. Try again later."

// takePlaces takes n places for large reads as a session would.
func (e *env) takePlaces(n int) (release func()) {
	e.t.Helper()
	releases := make([]func(), n)
	for i := range releases {
		r, err := e.entries.LargeRead(context.Background(), false)
		if err != nil {
			e.t.Fatalf("place %d of %d: %v", i+1, n, err)
		}
		releases[i] = r
	}
	return func() {
		for _, r := range releases {
			r()
		}
	}
}

func TestLargeReadRoutes(t *testing.T) {
	e := newTokenEnv(t)
	e.entries.LargeReadWait = 10 * time.Millisecond
	const period = "date_from=2027-01-01&date_to=2027-01-31"
	paths := []string{
		"/billing",
		"/billing/selection",
		"/exports/entries.csv",
		"/exports/breakdown.csv?group_by=user&" + period,
		"/exports/trip-log.csv?" + period,
		"/reports/summary?" + period,
		"/reports/outstanding",
		"/reports/breakdown?group_by=user&" + period,
		"/reports/trip-log?" + period,
	}
	release := e.takePlaces(2)
	for _, path := range paths {
		rec := e.get(e.base+path, e.alice)
		expectLimited(t, rec, msgBusy, "10")
	}
	for _, path := range []string{"/entries", "/week?start=2027-01-11"} {
		expectStatus(t, e.get(e.base+path, e.alice), http.StatusOK, "")
	}
	release()
	for _, path := range paths {
		expectStatus(t, e.get(e.base+path, e.alice), http.StatusOK, "")
	}
	// Every route gave its place back.
	e.takePlaces(2)()
	// Tokens share one of the places.
	token, err := e.entries.LargeRead(context.Background(), true)
	e.must(err)
	defer token()
	expectLimited(t, e.bearer("GET", e.base+"/reports/summary?"+period, "", e.agent), msgBusy, "10")
	expectStatus(t, e.get(e.base+"/reports/summary?"+period, e.alice), http.StatusOK, "")
}

// firstWrite calls on in the first Write of a response.
type firstWrite struct {
	*httptest.ResponseRecorder
	on func()
}

func (f *firstWrite) Write(p []byte) (int, error) {
	if on := f.on; on != nil {
		f.on = nil
		on()
	}
	return f.ResponseRecorder.Write(p)
}

func TestExportKeepsItsPlaceUntilItIsSent(t *testing.T) {
	e := newTokenEnv(t)
	e.entries.LargeReadWait = 10 * time.Millisecond
	export := func(on func()) {
		r := httptest.NewRequest("GET", e.base+"/exports/entries.csv", nil)
		r.AddCookie(&http.Cookie{Name: cookieName, Value: e.alice})
		e.router.ServeHTTP(&firstWrite{ResponseRecorder: httptest.NewRecorder(), on: on}, r)
	}

	wrote := false
	export(func() {
		wrote = true
		release := e.takePlaces(1)
		defer release()
		if _, err := e.entries.LargeRead(context.Background(), false); err == nil {
			t.Error("the export holds no place while it is written")
		}
	})
	if !wrote {
		t.Fatal("nothing was written")
	}
	e.takePlaces(2)()

	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("the writer did not crash")
			}
		}()
		export(func() { panic("crash") })
	}()
	e.takePlaces(2)()
}
