package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/go-chi/chi/v5"
)

type fakeDB struct {
	err    error
	closed atomic.Bool
}

func (f *fakeDB) Ping(context.Context) error { return f.err }
func (f *fakeDB) Close() error               { f.closed.Store(true); return nil }

var dist = fstest.MapFS{
	"index.html":             {Data: []byte(`<div id="app"></div>`)},
	"assets/index-3fa1c2.js": {Data: []byte("1")},
}

func newTestServer(t *testing.T, db *fakeDB) (*Server, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	s := newServer(Deps{
		Version: "9.9.9", DB: db, Dist: dist,
		Logger: slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}, func(r chi.Router) {
		r.Get("/api/v1/boom", func(http.ResponseWriter, *http.Request) { panic("kaboom") })
		r.Get("/boom", func(http.ResponseWriter, *http.Request) { panic("kaboom") })
	})
	return s, logs
}

func request(s *Server, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestExamples(t *testing.T) {
	s, _ := newTestServer(t, &fakeDB{})
	tests := []struct {
		method, target string
		status         int
		body           string
		cache          string
	}{
		{"GET", "/api/v1/meta", 200, `{"api_version":"v1","version":"9.9.9"}`, ""},
		{"POST", "/api/v1/meta", 405, `{"error":{"code":"method_not_allowed","message":"Method not allowed."}}`, ""},
		{"GET", "/api/v1/nothing", 404, `{"error":{"code":"not_found","message":"Not found."}}`, ""},
		{"GET", "/api/unknown", 404, `{"error":{"code":"not_found","message":"Not found."}}`, ""},
		{"GET", "/api", 404, `{"error":{"code":"not_found","message":"Not found."}}`, ""},
		{"GET", "/mcp/x", 404, `{"error":{"code":"not_found","message":"Not found."}}`, ""},
		{"GET", "/reports/2026", 200, `<div id="app">`, "no-cache"},
		{"GET", "/assets/index-3fa1c2.js", 200, "1", "public, max-age=31536000, immutable"},
		{"GET", "/assets/gone.js", 404, "not found", ""},
		{"GET", "/.gitkeep", 404, "not found", ""},
		{"POST", "/reports", 405, "method not allowed", ""},
		{"GET", "/healthz", 200, `{"status":"ok"}`, "no-store"},
		{"HEAD", "/healthz", 200, "", "no-store"},
		{"GET", "/readyz", 200, `{"ready":true}`, "no-store"},
		{"HEAD", "/readyz", 200, "", "no-store"},
	}
	for _, tt := range tests {
		rec := request(s, tt.method, tt.target)
		if rec.Code != tt.status {
			t.Errorf("%s %s: status %d, want %d", tt.method, tt.target, rec.Code, tt.status)
		}
		if !strings.Contains(strings.ToLower(rec.Body.String()), strings.ToLower(tt.body)) {
			t.Errorf("%s %s: body %q, want %q", tt.method, tt.target, rec.Body, tt.body)
		}
		if tt.cache != "" && rec.Header().Get("Cache-Control") != tt.cache {
			t.Errorf("%s %s: cache %q, want %q", tt.method, tt.target, rec.Header().Get("Cache-Control"), tt.cache)
		}
		if strings.HasPrefix(tt.target, "/api") || strings.HasPrefix(tt.target, "/mcp") || strings.HasPrefix(tt.target, "/healthz") || strings.HasPrefix(tt.target, "/readyz") {
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("%s %s: content type %q", tt.method, tt.target, ct)
			}
		}
	}
}

func TestMCPIsMounted(t *testing.T) {
	s, logs := newTestServer(t, &fakeDB{})
	for _, method := range []string{"GET", "POST"} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(method, "http://localhost/mcp?q=hidden", strings.NewReader("hidden body")))
		if rec.Code != 401 || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: %d %s", method, rec.Code, rec.Body)
		}
	}
	// A foreign host is refused with the API's envelope.
	if rec := request(s, "POST", "http://evil.example/mcp"); rec.Code != 403 || !strings.Contains(rec.Body.String(), `"code":"forbidden_host"`) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if strings.Contains(logs.String(), "hidden") {
		t.Error("request log holds more than the path", logs)
	}
}

func TestReadiness(t *testing.T) {
	db := &fakeDB{}
	s, _ := newTestServer(t, db)
	if rec := request(s, "GET", "/readyz"); rec.Code != 200 {
		t.Fatalf("ready: %d", rec.Code)
	}
	db.err = errors.New("disk gone")
	rec := request(s, "GET", "/readyz")
	if rec.Code != 503 || strings.TrimSpace(rec.Body.String()) != `{"ready":false,"reason":"database unavailable"}` {
		t.Fatalf("db down: %d %s", rec.Code, rec.Body)
	}
	db.err = nil
	s.ready.Store(false)
	rec = request(s, "GET", "/readyz")
	if rec.Code != 503 || strings.TrimSpace(rec.Body.String()) != `{"ready":false,"reason":"shutting down"}` {
		t.Fatalf("shutting down: %d %s", rec.Code, rec.Body)
	}
	if rec := request(s, "GET", "/healthz"); rec.Code != 200 {
		t.Fatalf("healthz must stay 200 while not ready: %d", rec.Code)
	}
}

func TestSecurityHeadersOnEveryResponse(t *testing.T) {
	s, _ := newTestServer(t, &fakeDB{})
	for _, target := range []string{"/", "/api/v1/meta", "/api/v1/nope", "/healthz", "/readyz", "/assets/gone.js", "/boom"} {
		rec := request(s, "GET", target)
		want := map[string]string{
			"Content-Security-Policy": "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'",
			"X-Content-Type-Options":  "nosniff",
			"Referrer-Policy":         "no-referrer",
			"X-Frame-Options":         "DENY",
		}
		for k, v := range want {
			if got := rec.Header().Get(k); got != v {
				t.Errorf("%s %s: %q, want %q", target, k, got, v)
			}
		}
	}
}

func TestPanicBecomesEnvelopeAndIsLogged(t *testing.T) {
	s, logs := newTestServer(t, &fakeDB{})
	rec := request(s, "GET", "/api/v1/boom")
	if rec.Code != 500 || strings.TrimSpace(rec.Body.String()) != `{"error":{"code":"internal","message":"Internal server error."}}` {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if !strings.Contains(logs.String(), "panic") || !strings.Contains(logs.String(), "kaboom") {
		t.Errorf("panic not logged: %s", logs)
	}
	rec = request(s, "GET", "/boom")
	if rec.Code != 500 || strings.Contains(rec.Body.String(), "{") {
		t.Fatalf("non-API panic: %d %s", rec.Code, rec.Body)
	}
}

func TestRequestIDIsServerGenerated(t *testing.T) {
	s, logs := newTestServer(t, &fakeDB{})
	req := httptest.NewRequest("GET", "/api/v1/meta", nil)
	req.Header.Set("X-Request-Id", "client-chosen-value")
	s.Handler().ServeHTTP(httptest.NewRecorder(), req)
	if strings.Contains(logs.String(), "client-chosen-value") {
		t.Errorf("a client header value reached the log: %s", logs)
	}
	var e map[string]any
	if err := json.Unmarshal(logs.Bytes(), &e); err != nil {
		t.Fatal(err)
	}
	if id, _ := e["request_id"].(string); len(id) < 8 {
		t.Errorf("request_id %q should be a generated id", id)
	}
}

func TestSlowShutdownStillExitsCleanly(t *testing.T) {
	old := shutdownTimeout
	shutdownTimeout = 50 * time.Millisecond
	defer func() { shutdownTimeout = old }()
	db := &fakeDB{}
	s, _ := newTestServer(t, db)
	release := make(chan struct{})
	s.handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, ln) }()
	go func() { _, _ = http.Get("http://" + ln.Addr().String() + "/") }()
	time.Sleep(200 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	close(release)
	if !db.closed.Load() {
		t.Error("database not closed")
	}
}

func TestRequestLog(t *testing.T) {
	s, logs := newTestServer(t, &fakeDB{})
	req := httptest.NewRequest("GET", "/api/v1/me?token=secret", nil)
	req.Header.Set("Authorization", "Bearer secret") // answered 401: not a token
	req.AddCookie(&http.Cookie{Name: "session", Value: "secret"})
	s.Handler().ServeHTTP(httptest.NewRecorder(), req)
	request(s, "GET", "/healthz")

	var entries []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, e)
	}
	if len(entries) != 2 {
		t.Fatalf("want 2 log lines, got %d: %s", len(entries), logs)
	}
	e := entries[0]
	if e["level"] != "INFO" || e["method"] != "GET" || e["path"] != "/api/v1/me" || e["status"] != float64(401) || e["request_id"] == "" || e["request_id"] == nil {
		t.Errorf("bad entry %v", e)
	}
	if _, ok := e["duration_ms"]; !ok {
		t.Errorf("no duration_ms: %v", e)
	}
	if entries[1]["level"] != "DEBUG" || entries[1]["path"] != "/healthz" {
		t.Errorf("health check should log at debug: %v", entries[1])
	}
	if strings.Contains(logs.String(), "secret") {
		t.Errorf("log leaked request data: %s", logs)
	}
}

func TestRunShutsDownGracefully(t *testing.T) {
	db := &fakeDB{}
	s, logs := newTestServer(t, db)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx, ln) }()

	url := "http://" + ln.Addr().String()
	var resp *http.Response
	for range 50 {
		resp, err = http.Get(url + "/healthz")
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	if !db.closed.Load() {
		t.Error("database not closed")
	}
	if s.ready.Load() {
		t.Error("still marked ready")
	}
	if n := strings.Count(logs.String(), `"msg":"shutdown"`); n != 1 {
		t.Errorf("shutdown logged %d times", n)
	}
	if _, err := http.Get(url + "/healthz"); err == nil {
		t.Error("still accepting connections")
	}
}

func TestHTTPServerTimeouts(t *testing.T) {
	s, _ := newTestServer(t, &fakeDB{})
	h := s.httpServer()
	if h.ReadHeaderTimeout != 10*time.Second || h.ReadTimeout != 30*time.Second || h.WriteTimeout != 60*time.Second ||
		h.IdleTimeout != 120*time.Second || h.MaxHeaderBytes != 64<<10 {
		t.Errorf("timeouts: %+v", h)
	}
}
