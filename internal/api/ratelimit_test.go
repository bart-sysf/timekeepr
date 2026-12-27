package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

const badToken = "tkr_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func expectLimited(t *testing.T, rec *httptest.ResponseRecorder, message, retryAfter string) {
	t.Helper()
	if rec.Code != 429 || errCode(t, rec) != "rate_limited" || !strings.Contains(rec.Body.String(), message) || rec.Header().Get("Retry-After") != retryAfter {
		t.Fatalf("%d %q %s, want 429 rate_limited %q after %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body, message, retryAfter)
	}
}

func TestTokenRequestLimit(t *testing.T) {
	e := newTokenEnv(t)
	path := e.base + "/entries"
	for i := range 300 {
		if rec := e.bearer("GET", path, "", e.agent); rec.Code != 200 {
			t.Fatalf("request %d: %d %s", i+1, rec.Code, rec.Body)
		}
	}
	expectLimited(t, e.bearer("GET", path, "", e.agent), "Too many requests with this token. Try again later.", "60")
	if rec := e.bearer("GET", path, "", e.reports); rec.Code != 200 {
		t.Fatalf("another token: %d %s", rec.Code, rec.Body)
	}
	if rec := e.get(path, e.alice); rec.Code != 200 {
		t.Fatalf("session: %d %s", rec.Code, rec.Body)
	}
}

func TestTokenFailureLimit(t *testing.T) {
	e := newTokenEnv(t)
	path := e.base + "/entries"
	// A header that presents no bearer secret is not a failed attempt.
	for range 61 {
		expectStatus(t, e.do(req{method: "GET", path: path, header: map[string]string{"Authorization": "Basic abc"}}), 401, "unauthenticated")
	}
	if rec := e.bearer("GET", path, "", e.agent); rec.Code != 200 {
		t.Fatalf("after malformed headers: %d %s", rec.Code, rec.Body)
	}
	for range 60 {
		expectStatus(t, e.bearer("GET", path, "", badToken), 401, "unauthenticated")
	}
	expectLimited(t, e.bearer("GET", path, "", e.agent), "Too many failed token attempts. Try again later.", "60")
	if rec := e.do(req{method: "GET", path: path, remote: "198.51.100.7:4000", header: map[string]string{"Authorization": "Bearer " + e.agent}}); rec.Code != 200 {
		t.Fatalf("another address: %d %s", rec.Code, rec.Body)
	}
	// Requests without an Authorization header are never affected.
	if rec := e.get(path, e.alice); rec.Code != 200 {
		t.Fatalf("session: %d %s", rec.Code, rec.Body)
	}
	expectStatus(t, e.do(req{method: "GET", path: path}), 401, "unauthenticated")
}

func TestTokenFailureLimitUsesTrustedProxies(t *testing.T) {
	e := newEnv(t, origin, netip.MustParsePrefix("203.0.113.5/32"))
	from := func(client string) *httptest.ResponseRecorder {
		return e.bearer("GET", "/organizations", "", badToken, "X-Forwarded-For", client)
	}
	for range 60 {
		expectStatus(t, from("198.51.100.7"), 401, "unauthenticated")
	}
	expectLimited(t, from("198.51.100.7"), "Too many failed token attempts. Try again later.", "60")
	expectStatus(t, from("198.51.100.8"), 401, "unauthenticated")
}

// hold takes n places for running requests of the token behind secret.
func (e *env) hold(secret string, n int) (release func()) {
	e.t.Helper()
	p, err := e.tokens.Authenticate(context.Background(), secret)
	e.must(err)
	releases := make([]func(), n)
	for i := range releases {
		r, ok := e.tokens.Acquire(p.TokenID)
		if !ok {
			e.t.Fatalf("place %d of %d refused", i+1, n)
		}
		releases[i] = r
	}
	return func() {
		for _, r := range releases {
			r()
		}
	}
}

func TestTokenRequestsAtTheSameTime(t *testing.T) {
	e := newTokenEnv(t)
	path := e.base + "/entries"
	release := e.hold(e.agent, 8)
	expectLimited(t, e.bearer("GET", path, "", e.agent), "Too many requests at the same time with this token. Try again later.", "1")
	if rec := e.bearer("GET", path, "", e.reports); rec.Code != 200 {
		t.Fatalf("another token: %d %s", rec.Code, rec.Body)
	}
	if rec := e.get(path, e.alice); rec.Code != 200 {
		t.Fatalf("session: %d %s", rec.Code, rec.Body)
	}
	release()
	if rec := e.bearer("GET", path, "", e.agent); rec.Code != 200 {
		t.Fatalf("after the release: %d %s", rec.Code, rec.Body)
	}
}

func TestPanicGivesTheTokenPlaceBack(t *testing.T) {
	e := newTokenEnv(t)
	h := &handlers{Deps: Deps{Tokens: e.tokens}}
	crash := h.requireAuth(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("crash") }))
	for range 8 {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatal("the handler did not run")
				}
			}()
			r := httptest.NewRequest("GET", "/", nil)
			r.Header.Set("Authorization", "Bearer "+e.agent)
			crash.ServeHTTP(httptest.NewRecorder(), r)
		}()
	}
	e.hold(e.agent, 8)()
}

func TestTokenFailuresCountPerNetwork(t *testing.T) {
	e := newEnv(t, origin)
	from := func(remote string) *httptest.ResponseRecorder {
		return e.do(req{method: "GET", path: "/organizations", remote: remote, header: map[string]string{"Authorization": "Bearer " + badToken}})
	}
	for range 30 {
		expectStatus(t, from("[2001:db8:1:2::1]:4000"), 401, "unauthenticated")
		expectStatus(t, from("[2001:db8:1:2:3::9]:4000"), 401, "unauthenticated")
		expectStatus(t, from("[fd00:1:2:3::1]:4000"), 401, "unauthenticated")
		expectStatus(t, from("[fd00:1:2:3::2]:4000"), 401, "unauthenticated")
	}
	expectLimited(t, from("[2001:db8:1:2::7]:4000"), "Too many failed token attempts. Try again later.", "60")
	expectStatus(t, from("[fd00:1:2:3::1]:4000"), 401, "unauthenticated")
}

func TestLoginAttemptsCountPerNetwork(t *testing.T) {
	e := newEnv(t, origin)
	// A one-letter name costs no hash and counts for the address only.
	from := func(remote string) *httptest.ResponseRecorder {
		return e.do(req{method: "POST", path: "/auth/login", body: `{"username":"a","password":"x"}`, remote: remote})
	}
	for range 10 {
		expectStatus(t, from("[2001:db8:1:2::1]:4000"), 401, "invalid_credentials")
		expectStatus(t, from("[2001:db8:1:2:3::9]:4000"), 401, "invalid_credentials")
	}
	expectStatus(t, from("[2001:db8:1:2::7]:4000"), 429, "rate_limited")
	expectStatus(t, from("[2001:db8:1:3::1]:4000"), 401, "invalid_credentials")
}
