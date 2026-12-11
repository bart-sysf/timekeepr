package api

import (
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

const badToken = "tkr_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func expectLimited(t *testing.T, rec *httptest.ResponseRecorder, message string) {
	t.Helper()
	if rec.Code != 429 || errCode(t, rec) != "rate_limited" || !strings.Contains(rec.Body.String(), message) || rec.Header().Get("Retry-After") != "60" {
		t.Fatalf("%d %q %s, want 429 rate_limited %q after 60", rec.Code, rec.Header().Get("Retry-After"), rec.Body, message)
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
	expectLimited(t, e.bearer("GET", path, "", e.agent), "Too many requests with this token. Try again later.")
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
	expectLimited(t, e.bearer("GET", path, "", e.agent), "Too many failed token attempts. Try again later.")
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
	expectLimited(t, from("198.51.100.7"), "Too many failed token attempts. Try again later.")
	expectStatus(t, from("198.51.100.8"), 401, "unauthenticated")
}
