package mcpserver

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

const badToken = "tkr_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func (e *env) expectLimited(header http.Header, message string) {
	e.t.Helper()
	res, body := e.send(request{header: header})
	if res.StatusCode != 429 || res.Header.Get("Retry-After") != "60" || strings.TrimSpace(body) != message ||
		!strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") {
		e.t.Fatalf("%d %q %q %q, want 429 %q after 60", res.StatusCode, res.Header.Get("Retry-After"), res.Header.Get("Content-Type"), body, message)
	}
}

func (e *env) expectCode(header http.Header, want int) {
	e.t.Helper()
	if res, body := e.send(request{header: header}); res.StatusCode != want {
		e.t.Fatalf("%d %s, want %d", res.StatusCode, body, want)
	}
}

func TestMCPTokenRequestLimit(t *testing.T) {
	e := newEnv(t, "")
	for range 300 {
		e.expectCode(auth1(e.agent), 200)
	}
	e.expectLimited(auth1(e.agent), "too many requests")
	e.expectCode(auth1(e.reports), 200)
}

func TestMCPTokenFailureLimit(t *testing.T) {
	e := newEnv(t, "")
	// Neither a missing nor a non-Bearer header is a failed attempt.
	for range 61 {
		e.expectCode(nil, 401)
		e.expectCode(http.Header{"Authorization": {"Basic abc"}}, 401)
		e.expectCode(http.Header{"Authorization": {"Bearer " + badToken, "Bearer " + badToken}}, 401)
	}
	e.expectCode(auth1(e.agent), 200)
	for range 60 {
		e.expectCode(auth1(badToken), 401)
	}
	e.expectLimited(auth1(e.agent), "too many failed token attempts")
	// The SDK also accepts other white space after the scheme.
	e.expectLimited(http.Header{"Authorization": {"bearer\t" + e.agent}}, "too many failed token attempts")
	e.expectCode(nil, 401)
}

func TestMCPTokenFailureLimitUsesTrustedProxies(t *testing.T) {
	e := newEnv(t, "")
	deps := e.deps
	deps.Trusted = []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")}
	e.server = httptest.NewServer(Handler(deps))
	t.Cleanup(e.server.Close)
	from := func(client, secret string) http.Header {
		h := auth1(secret)
		h.Set("X-Forwarded-For", client)
		return h
	}
	for range 60 {
		e.expectCode(from("198.51.100.7", badToken), 401)
	}
	e.expectLimited(from("198.51.100.7", e.agent), "too many failed token attempts")
	e.expectCode(from("198.51.100.8", e.agent), 200)
}
