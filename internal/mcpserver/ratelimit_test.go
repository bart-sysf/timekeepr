package mcpserver

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

const badToken = "tkr_AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func (e *env) expectLimited(header http.Header, message, retryAfter string) {
	e.t.Helper()
	res, body := e.send(request{header: header})
	if res.StatusCode != 429 || res.Header.Get("Retry-After") != retryAfter || strings.TrimSpace(body) != message ||
		!strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") {
		e.t.Fatalf("%d %q %q %q, want 429 %q after %s", res.StatusCode, res.Header.Get("Retry-After"), res.Header.Get("Content-Type"), body, message, retryAfter)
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
	e.expectLimited(auth1(e.agent), "too many requests", "60")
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
	e.expectLimited(auth1(e.agent), "too many failed token attempts", "60")
	// The SDK also accepts other white space after the scheme.
	e.expectLimited(http.Header{"Authorization": {"bearer\t" + e.agent}}, "too many failed token attempts", "60")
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
	e.expectLimited(from("198.51.100.7", e.agent), "too many failed token attempts", "60")
	e.expectCode(from("198.51.100.8", e.agent), 200)
}

const batchRefused = "batch requests are not supported; send one message per request"

// twoRegistrations is a list of two register_time calls.
func (e *env) twoRegistrations() string {
	call := func(id int, key string) args {
		return args{"jsonrpc": "2.0", "id": id, "method": "tools/call",
			"params": args{"name": "register_time", "arguments": e.timeArgs(args{"billable": "billable", "idempotency_key": key})}}
	}
	return e.asJSON([]any{call(1, "list-1"), call(2, "list-2")})
}

func TestMCPTakesOneMessagePerRequest(t *testing.T) {
	e := newEnv(t, "")
	list := e.twoRegistrations()
	for _, version := range []string{"", "2025-03-26", "2025-06-18"} {
		for _, body := range []string{list, " \t\r\n" + list} {
			h := auth1(e.agent)
			if version != "" {
				h.Set("Mcp-Protocol-Version", version)
			}
			res, got := e.send(request{header: h, body: body})
			if res.StatusCode != 400 || strings.TrimSpace(got) != batchRefused || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/plain") {
				t.Fatalf("version %q: %d %q", version, res.StatusCode, got)
			}
		}
	}
	if n := e.count("SELECT count(*) FROM time_entries"); n != 0 {
		t.Fatalf("%d time entries", n)
	}
	e.expectCode(auth1(e.agent), 200)
	res, got := e.send(request{header: auth1(e.agent), body: strings.Repeat(" ", maxBodyBytes) + "{"})
	if res.StatusCode != 413 || strings.TrimSpace(got) != "request body exceeds 65536 bytes" {
		t.Fatalf("too large: %d %q", res.StatusCode, got)
	}
}

func TestMCPListCountsAsOneRequest(t *testing.T) {
	e := newEnv(t, "")
	for range 300 {
		if res, got := e.send(request{header: auth1(e.agent), body: "[]"}); res.StatusCode != 400 {
			t.Fatalf("%d %q", res.StatusCode, got)
		}
	}
	e.expectLimited(auth1(e.agent), "too many requests", "60")
}

func TestMCPTokenRequestsAtTheSameTime(t *testing.T) {
	e := newEnv(t, "")
	p, err := e.deps.Tokens.Authenticate(e.ctx, e.agent)
	e.must(err)
	var releases []func()
	for range 8 {
		release, ok := e.deps.Tokens.Acquire(p.TokenID)
		if !ok {
			t.Fatal("refused")
		}
		releases = append(releases, release)
	}
	e.expectLimited(auth1(e.agent), "too many concurrent requests", "1")
	e.expectCode(auth1(e.reports), 200)
	for _, release := range releases {
		release()
	}
	// Each request gives its place back.
	for range 9 {
		e.expectCode(auth1(e.agent), 200)
	}
}
