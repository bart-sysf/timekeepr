package api

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/bart-sysf/timekeepr/internal/admin"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

const (
	origin   = "https://timekeepr.example.com"
	password = "correct-horse-example-1"
)

func TestMain(m *testing.M) {
	auth.SetHashParams(auth.HashParams{Time: 1, MemoryKiB: 64, Threads: 1})
	m.Run()
}

type env struct {
	t      *testing.T
	db     *database.DB
	auth   *auth.Service
	admin  *admin.Service
	router http.Handler
	now    time.Time

	tokens  *tokens.Service
	entries *entries.Service
}

func newEnv(t *testing.T, externalOrigin string, trusted ...netip.Prefix) *env {
	t.Helper()
	db, err := database.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e := &env{t: t, db: db, now: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)}
	clock := func() time.Time { return e.now }
	e.auth = auth.NewService(db, 720*time.Hour, 168*time.Hour)
	e.auth.Now = clock
	e.auth.Limiter = auth.NewLimiter(clock)
	e.admin = admin.New(db)
	e.admin.Now = clock
	e.entries = &entries.Service{DB: db}
	e.tokens = &tokens.Service{DB: db, Now: clock, Limits: auth.NewTokenLimiter(clock)}
	e.router = Router(Deps{Version: "1.2.3", Auth: e.auth, Orgs: &organization.Service{DB: db}, Catalog: &catalog.Service{DB: db}, Entries: e.entries, ExternalOrigin: externalOrigin, Trusted: trusted,
		Tokens: e.tokens})
	return e
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) user(name string) {
	e.t.Helper()
	_, err := e.admin.CreateUser(context.Background(), name, strings.ToUpper(name[:1])+name[1:]+" Example", password)
	e.must(err)
}

func (e *env) org(name, slug string) {
	e.t.Helper()
	e.must(e.admin.CreateOrg(context.Background(), name, slug, "Europe/Amsterdam"))
}

func (e *env) add(slug, user string) {
	e.t.Helper()
	_, err := e.admin.AddMember(context.Background(), slug, user)
	e.must(err)
}

type req struct {
	method, path, body, cookie string
	remote                     string // overrides the default peer address
	header                     map[string]string
}

func (e *env) do(r req) *httptest.ResponseRecorder {
	e.t.Helper()
	var body io.Reader
	if r.body != "" {
		body = strings.NewReader(r.body)
	}
	hr := httptest.NewRequest(r.method, r.path, body)
	hr.RemoteAddr = cmp.Or(r.remote, "203.0.113.5:4000")
	if unsafeMethod(r.method) {
		hr.Header.Set("Origin", origin)
		hr.Header.Set("Sec-Fetch-Site", "same-origin")
	}
	if r.body != "" {
		hr.Header.Set("Content-Type", "application/json")
	}
	for k, v := range r.header {
		if v == "" {
			hr.Header.Del(k)
		} else {
			hr.Header.Set(k, v)
		}
	}
	if r.cookie != "" {
		hr.AddCookie(&http.Cookie{Name: cookieName, Value: r.cookie})
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, hr)
	return rec
}

func (e *env) login(name string) string {
	e.t.Helper()
	rec := e.do(req{method: "POST", path: "/auth/login", body: `{"username":"` + name + `","password":"` + password + `"}`})
	if rec.Code != 200 {
		e.t.Fatalf("login %s: %d %s", name, rec.Code, rec.Body)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == cookieName {
			return c.Value
		}
	}
	e.t.Fatal("no session cookie")
	return ""
}

func (e *env) get(path, token string) *httptest.ResponseRecorder {
	return e.do(req{method: "GET", path: path, cookie: token})
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var b struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatalf("%d %q: %v", rec.Code, rec.Body, err)
	}
	return b.Error.Code
}

func expectStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || (code != "" && errCode(t, rec) != code) {
		t.Fatalf("got %d %s, want %d %s", rec.Code, rec.Body, status, code)
	}
}

func TestLoginSetsTheSessionCookie(t *testing.T) {
	for _, tc := range []struct {
		origin string
		secure bool
	}{{origin, true}, {"http://127.0.0.1:8080", false}, {"", false}} {
		e := newEnv(t, tc.origin)
		e.user("alice")
		hdr := map[string]string{"Origin": tc.origin}
		rec := e.do(req{method: "POST", path: "/auth/login", body: `{"username":"Alice","password":"` + password + `"}`, header: hdr})
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%q: %d %v", tc.origin, rec.Code, rec.Header())
		}
		var c *http.Cookie
		for _, got := range rec.Result().Cookies() {
			c = got
		}
		if c == nil || c.Name != "timekeepr_session" || len(c.Value) != 43 || c.Path != "/" || !c.HttpOnly ||
			c.SameSite != http.SameSiteLaxMode || c.Secure != tc.secure || c.MaxAge != 2592000 {
			t.Fatalf("%q: %+v", tc.origin, c)
		}
		var me struct {
			ID, Username string
			DisplayName  string `json:"display_name"`
			Preferences  map[string]any
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil || me.Username != "alice" || me.DisplayName != "Alice Example" || me.ID == "" ||
			len(me.Preferences) != 2 || me.Preferences["language"] != nil || me.Preferences["theme"] != nil {
			t.Fatalf("%s %v", rec.Body, err)
		}
		if strings.Contains(rec.Body.String(), "password") {
			t.Fatal("login response mentions the password")
		}
	}
}

func TestLoginFailures(t *testing.T) {
	e := newEnv(t, origin)
	e.user("alice")
	e.user("bob")
	_, err := e.admin.SetDisabled(context.Background(), "bob", true)
	e.must(err)
	const want = `{"error":{"code":"invalid_credentials","message":"Incorrect username or password."}}`
	for _, body := range []string{
		`{"username":"alice","password":"wrong-password-123"}`, `{"username":"ghost","password":"` + password + `"}`,
		`{"username":"bob","password":"` + password + `"}`,
	} {
		rec := e.do(req{method: "POST", path: "/auth/login", body: body})
		if rec.Code != 401 || strings.TrimSpace(rec.Body.String()) != want {
			t.Errorf("%s: %d %s", body, rec.Code, rec.Body)
		}
	}
	rec := e.do(req{method: "POST", path: "/auth/login", body: `{"username":"","password":""}`})
	expectStatus(t, rec, 422, "validation_failed")
	if !strings.Contains(rec.Body.String(), `"fields":[{"field":"username","code":"required"},{"field":"password","code":"required"}]`) {
		t.Fatal(rec.Body)
	}
	expectStatus(t, e.do(req{method: "POST", path: "/auth/login", body: `{"username":"a","password":"b","extra":1}`}), 400, "invalid_request")
	expectStatus(t, e.do(req{method: "POST", path: "/auth/login", body: `{nope`}), 400, "invalid_request")
	expectStatus(t, e.do(req{method: "POST", path: "/auth/login", body: `{"username":"a","password":"b"} {}`}), 400, "invalid_request")
	expectStatus(t, e.do(req{method: "POST", path: "/auth/login"}), 400, "invalid_request")
	big := `{"username":"a","password":"` + strings.Repeat("x", 70<<10) + `"}`
	expectStatus(t, e.do(req{method: "POST", path: "/auth/login", body: big}), 413, "request_too_large")
}

func TestLoginRateLimit(t *testing.T) {
	e := newEnv(t, origin)
	e.user("alice")
	for range 5 {
		expectStatus(t, e.do(req{method: "POST", path: "/auth/login", body: `{"username":"alice","password":"wrong-password-123"}`}), 401, "invalid_credentials")
	}
	rec := e.do(req{method: "POST", path: "/auth/login", body: `{"username":"alice","password":"` + password + `"}`})
	expectStatus(t, rec, 429, "rate_limited")
	if rec.Header().Get("Retry-After") != "900" || !strings.Contains(rec.Body.String(), "Too many login attempts. Try again later.") {
		t.Fatalf("%v %s", rec.Header(), rec.Body)
	}
	e.now = e.now.Add(7*time.Minute + 30*time.Second + 500*time.Millisecond)
	if got := e.do(req{method: "POST", path: "/auth/login", body: `{}`}); got.Code != 422 {
		t.Fatalf("an empty login should be validated before the limiter: %d", got.Code)
	}
	rec = e.do(req{method: "POST", path: "/auth/login", body: `{"username":"alice","password":"x"}`})
	if rec.Header().Get("Retry-After") != "450" {
		t.Fatalf("retry-after rounds up to whole seconds: %q", rec.Header().Get("Retry-After"))
	}
}

func TestClientIPComesFromTrustedProxies(t *testing.T) {
	e := newEnv(t, origin, netip.MustParsePrefix("203.0.113.0/24"))
	e.user("alice")
	for i := range 20 {
		e.do(req{method: "POST", path: "/auth/login", body: `{"username":"u` + strings.Repeat("x", i) + `","password":"x"}`,
			header: map[string]string{"X-Forwarded-For": "198.51.100.7, 203.0.113.9"}})
	}
	rec := e.do(req{method: "POST", path: "/auth/login", body: `{"username":"alice","password":"x"}`, header: map[string]string{"X-Forwarded-For": "198.51.100.7"}})
	expectStatus(t, rec, 429, "rate_limited")
	// Another client behind the same proxy is not affected.
	rec = e.do(req{method: "POST", path: "/auth/login", body: `{"username":"alice","password":"x"}`, header: map[string]string{"X-Forwarded-For": "198.51.100.8"}})
	expectStatus(t, rec, 401, "invalid_credentials")
}

func TestOriginAndMediaTypeChecks(t *testing.T) {
	e := newEnv(t, origin)
	e.user("alice")
	body := `{"username":"alice","password":"` + password + `"}`
	for name, tc := range map[string]struct {
		header map[string]string
		status int
		code   string
	}{
		"cross-site fetch metadata":              {map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": ""}, 403, "cross_origin"},
		"other origin":                           {map[string]string{"Origin": "https://other.example.org", "Sec-Fetch-Site": ""}, 403, "cross_origin"},
		"origin differs from the configured one": {map[string]string{"Origin": "https://timekeepr.example.com:8443", "Sec-Fetch-Site": "same-origin"}, 403, "cross_origin"},
		"no origin, no fetch metadata":           {map[string]string{"Origin": "", "Sec-Fetch-Site": ""}, 200, ""},
		"same origin":                            {nil, 200, ""},
		"text/plain":                             {map[string]string{"Content-Type": "text/plain"}, 415, "unsupported_media_type"},
		"no content type":                        {map[string]string{"Content-Type": ""}, 415, "unsupported_media_type"},
		"json with charset":                      {map[string]string{"Content-Type": "application/json; charset=utf-8"}, 200, ""},
		"form encoded":                           {map[string]string{"Content-Type": "application/x-www-form-urlencoded"}, 415, "unsupported_media_type"},
	} {
		rec := e.do(req{method: "POST", path: "/auth/login", body: body, header: tc.header})
		if rec.Code != tc.status || (tc.code != "" && errCode(t, rec) != tc.code) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	rec := e.do(req{method: "POST", path: "/auth/login", body: body, header: map[string]string{"Origin": "https://other.example.org", "Sec-Fetch-Site": ""}})
	if rec.Body.String() != `{"error":{"code":"cross_origin","message":"Cross-origin request rejected."}}`+"\n" {
		t.Fatal(rec.Body)
	}
	// Unknown body length counts as non-empty.
	hr := httptest.NewRequest("POST", "/auth/login", io.NopCloser(strings.NewReader(body)))
	hr.Header.Set("Content-Type", "text/plain")
	hr.Header.Set("Origin", origin)
	if hr.ContentLength != -1 {
		t.Fatalf("test setup: content length %d", hr.ContentLength)
	}
	rr := httptest.NewRecorder()
	e.router.ServeHTTP(rr, hr)
	expectStatus(t, rr, 415, "unsupported_media_type")
	// A bodyless unsafe request needs no media type; safe methods are never origin-checked.
	expectStatus(t, e.do(req{method: "POST", path: "/auth/logout", header: map[string]string{"Origin": "https://other.example.org", "Sec-Fetch-Site": ""}}), 403, "cross_origin")
	if got := e.do(req{method: "GET", path: "/meta", header: map[string]string{"Origin": "https://other.example.org"}}); got.Code != 200 {
		t.Fatal(got.Code)
	}
}

func TestDevWithoutAnOriginSkipsTheExactOriginMatch(t *testing.T) {
	e := newEnv(t, "")
	e.user("alice")
	rec := e.do(req{method: "POST", path: "/auth/login", body: `{"username":"alice","password":"` + password + `"}`,
		header: map[string]string{"Origin": "http://localhost:5173", "Sec-Fetch-Site": "same-origin"}})
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestMeAndPreferences(t *testing.T) {
	e := newEnv(t, origin)
	e.user("alice")
	expectStatus(t, e.get("/me", ""), 401, "unauthenticated")
	expectStatus(t, e.get("/me/preferences", ""), 401, "unauthenticated")
	expectStatus(t, e.do(req{method: "PATCH", path: "/me/preferences", body: `{"theme":"dark"}`}), 401, "unauthenticated")
	expectStatus(t, e.get("/me", "garbage"), 401, "unauthenticated")
	token := e.login("alice")
	if rec := e.get("/me", token); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"username":"alice"`) {
		t.Fatal(rec.Body)
	}
	patch := func(body string) *httptest.ResponseRecorder {
		return e.do(req{method: "PATCH", path: "/me/preferences", body: body, cookie: token})
	}
	if rec := patch(`{"language":"nl"}`); rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"language":"nl","theme":null}` {
		t.Fatal(rec.Body)
	}
	if rec := patch(`{"theme":"dark"}`); strings.TrimSpace(rec.Body.String()) != `{"language":"nl","theme":"dark"}` {
		t.Fatal(rec.Body)
	}
	if rec := patch(`{"language":null}`); strings.TrimSpace(rec.Body.String()) != `{"language":null,"theme":"dark"}` {
		t.Fatal(rec.Body)
	}
	if rec := patch(`{}`); strings.TrimSpace(rec.Body.String()) != `{"language":null,"theme":"dark"}` {
		t.Fatal(rec.Body)
	}
	if rec := e.get("/me/preferences", token); strings.TrimSpace(rec.Body.String()) != `{"language":null,"theme":"dark"}` {
		t.Fatal(rec.Body)
	}
	if rec := e.get("/me", token); !strings.Contains(rec.Body.String(), `"preferences":{"language":null,"theme":"dark"}`) {
		t.Fatal(rec.Body)
	}
	for _, body := range []string{`{"language":"fr"}`, `{"theme":"blue"}`, `{"language":5}`, `{"theme":true}`, `{"language":""}`} {
		expectStatus(t, patch(body), 422, "validation_failed")
	}
	rec := patch(`{"language":"fr","theme":"dark"}`)
	if !strings.Contains(rec.Body.String(), `"fields":[{"field":"language","code":"invalid"}]`) {
		t.Fatal(rec.Body)
	}
	expectStatus(t, patch(`{"colour":"red"}`), 400, "invalid_request")
	if rec := e.get("/me/preferences", token); strings.TrimSpace(rec.Body.String()) != `{"language":null,"theme":"dark"}` {
		t.Fatalf("a rejected patch changed state: %s", rec.Body)
	}
}

func TestLogout(t *testing.T) {
	e := newEnv(t, origin)
	e.user("alice")
	token := e.login("alice")
	rec := e.do(req{method: "POST", path: "/auth/logout", cookie: token})
	if rec.Code != 204 || rec.Body.Len() != 0 {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
	var c *http.Cookie
	for _, got := range rec.Result().Cookies() {
		c = got
	}
	if c == nil || c.Name != cookieName || c.MaxAge != -1 || c.Value != "" || !c.HttpOnly || !c.Secure {
		t.Fatalf("%+v", c)
	}
	if !strings.Contains(rec.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Fatal(rec.Header().Get("Set-Cookie"))
	}
	expectStatus(t, e.get("/me", token), 401, "unauthenticated")
	if rec := e.do(req{method: "POST", path: "/auth/logout", cookie: token}); rec.Code != 204 {
		t.Fatal(rec.Code)
	}
	if rec := e.do(req{method: "POST", path: "/auth/logout"}); rec.Code != 204 {
		t.Fatal(rec.Code)
	}
	var n int
	e.must(e.db.SQL().QueryRow("SELECT count(*) FROM audit_events WHERE action = 'session.logout'").Scan(&n))
	if n != 1 {
		t.Fatalf("%d logout events", n)
	}
}

func TestLoginReplacesThePresentedSession(t *testing.T) {
	e := newEnv(t, origin)
	e.user("alice")
	first := e.login("alice")
	rec := e.do(req{method: "POST", path: "/auth/login", body: `{"username":"alice","password":"` + password + `"}`, cookie: first})
	if rec.Code != 200 {
		t.Fatal(rec.Body)
	}
	expectStatus(t, e.get("/me", first), 401, "unauthenticated")
}

func TestSessionExpiry(t *testing.T) {
	e := newEnv(t, origin)
	e.user("alice")
	token := e.login("alice")
	e.now = e.now.Add(168 * time.Hour)
	expectStatus(t, e.get("/me", token), 401, "unauthenticated")
	token = e.login("alice")
	e.now = e.now.Add(720 * time.Hour)
	expectStatus(t, e.get("/me", token), 401, "unauthenticated")
}

func TestOrganizationsAndTenantIsolation(t *testing.T) {
	e := newEnv(t, origin)
	for _, u := range []string{"alice", "bob", "carol"} {
		e.user(u)
	}
	e.org("Sample Studio", "sample")
	e.org("Example Company", "example")
	e.org("Hidden Co", "hidden")
	e.add("sample", "alice")
	e.add("example", "alice")
	e.add("example", "bob")
	e.add("hidden", "carol")
	_, err := e.admin.SetArchived(context.Background(), "sample", true)
	e.must(err)

	alice, bob, carol := e.login("alice"), e.login("bob"), e.login("carol")
	type org struct {
		ID, Name, Slug, Timezone string
		Archived                 bool
		Version                  int64
	}
	list := func(token string) []org {
		rec := e.get("/organizations", token)
		var b struct{ Items []org }
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &b) != nil || b.Items == nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return b.Items
	}
	got := list(alice)
	if len(got) != 2 || got[0].Slug != "example" || got[1].Slug != "sample" || got[0].Archived || !got[1].Archived || got[0].Timezone != "Europe/Amsterdam" ||
		got[0].Version != 1 || got[1].Version != 2 {
		t.Fatalf("%+v", got)
	}
	if bobs := list(bob); len(bobs) != 1 || bobs[0].Slug != "example" {
		t.Fatalf("%+v", bobs)
	}
	if rec := e.get("/organizations", carol); strings.TrimSpace(rec.Body.String()) == `{"items":null}` {
		t.Fatal("null items")
	}
	expectStatus(t, e.get("/organizations", ""), 401, "unauthenticated")

	example, sample := got[0], got[1]
	if rec := e.get("/organizations/"+example.ID, bob); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"slug":"example"`) {
		t.Fatal(rec.Body)
	}
	// Bob never belonged to sample, hidden or a made-up ID; malformed IDs are 404 too.
	hidden := carolOrg(t, e, carol)
	for _, id := range []string{sample.ID, hidden, "0193b6a2-7c1e-7d3a-9f00-2b6d8e4a1c55", "nope", strings.ToUpper(example.ID), example.ID + "x"} {
		for _, suffix := range []string{"", "/members"} {
			expectStatus(t, e.get("/organizations/"+id+suffix, bob), 404, "not_found")
		}
	}
	expectStatus(t, e.get("/organizations/"+example.ID, ""), 401, "unauthenticated")
	expectStatus(t, e.get("/organizations/"+example.ID, carol), 404, "not_found")

	rec := e.get("/organizations/"+example.ID+"/members", alice)
	var members struct {
		Items []struct {
			ID, Username string
			DisplayName  string `json:"display_name"`
			Disabled     bool
		}
	}
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &members) != nil || len(members.Items) != 2 ||
		members.Items[0].Username != "alice" || members.Items[1].Username != "bob" || members.Items[0].DisplayName != "Alice Example" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "argon") {
		t.Fatal("members leak credentials")
	}
}

func carolOrg(t *testing.T, e *env, token string) string {
	t.Helper()
	var b struct{ Items []struct{ ID string } }
	if err := json.Unmarshal(e.get("/organizations", token).Body.Bytes(), &b); err != nil || len(b.Items) != 1 {
		t.Fatal(err)
	}
	return b.Items[0].ID
}

func TestAccessEndsOnTheNextRequest(t *testing.T) {
	e := newEnv(t, origin)
	for _, u := range []string{"alice", "bob", "carol"} {
		e.user(u)
	}
	e.org("Example Company", "example")
	e.org("Sample Studio", "sample")
	for _, u := range []string{"alice", "bob", "carol"} {
		e.add("example", u)
	}
	e.add("sample", "alice")
	alice, bob, carol := e.login("alice"), e.login("bob"), e.login("carol")
	ids := map[string]string{}
	var l struct{ Items []struct{ ID, Slug string } }
	e.must(json.Unmarshal(e.get("/organizations", alice).Body.Bytes(), &l))
	for _, o := range l.Items {
		ids[o.Slug] = o.ID
	}
	ctx := context.Background()

	// Removing a membership 404s that organization only; the session lives on.
	_, err := e.admin.RemoveMember(ctx, "example", "alice")
	e.must(err)
	expectStatus(t, e.get("/organizations/"+ids["example"], alice), 404, "not_found")
	expectStatus(t, e.get("/organizations/"+ids["sample"], alice), 200, "")
	expectStatus(t, e.get("/me", alice), 200, "")
	if rec := e.get("/organizations", alice); strings.Contains(rec.Body.String(), "example") {
		t.Fatal(rec.Body)
	}

	// Disabling ends the session.
	_, err = e.admin.SetDisabled(ctx, "bob", true)
	e.must(err)
	expectStatus(t, e.get("/me", bob), 401, "unauthenticated")
	expectStatus(t, e.get("/organizations/"+ids["example"], bob), 401, "unauthenticated")
	_, err = e.admin.SetDisabled(ctx, "bob", false)
	e.must(err)
	expectStatus(t, e.get("/me", bob), 401, "unauthenticated") // revoked for good

	// A password reset invalidates existing sessions.
	_, err = e.admin.SetPassword(ctx, "carol", "another-password-example")
	e.must(err)
	expectStatus(t, e.get("/me", carol), 401, "unauthenticated")
	rec := e.do(req{method: "POST", path: "/auth/login", body: `{"username":"carol","password":"` + password + `"}`})
	expectStatus(t, rec, 401, "invalid_credentials")
	rec = e.do(req{method: "POST", path: "/auth/login", body: `{"username":"carol","password":"another-password-example"}`})
	expectStatus(t, rec, 200, "")
}

func TestRouteTable(t *testing.T) {
	e := newEnv(t, origin)
	var got []string
	err := chi.Walk(e.router.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		got = append(got, method+" "+route)
		return nil
	})
	e.must(err)
	sort.Strings(got)
	want := []string{
		"GET /me", "GET /me/preferences", "GET /meta", "GET /organizations", "GET /organizations/{orgId}",
		"GET /organizations/{orgId}/members", "PATCH /me/preferences", "PATCH /organizations/{orgId}", "POST /auth/login", "POST /auth/logout",
	}
	for _, kind := range []string{"customers", "projects", "work-types", "routes"} {
		base := "/organizations/{orgId}/" + kind
		want = append(want, "GET "+base, "POST "+base, "GET "+base+"/{id}", "PATCH "+base+"/{id}", "POST "+base+"/{id}/archive", "POST "+base+"/{id}/restore")
	}
	want = append(want, "GET /organizations/{orgId}/projects/{id}/work-type-rules", "PUT /organizations/{orgId}/projects/{id}/work-type-rules/{workTypeId}")
	for _, kind := range []string{"time-entries", "mileage-entries"} {
		base := "/organizations/{orgId}/" + kind
		want = append(want, "POST "+base, "GET "+base+"/{id}", "PATCH "+base+"/{id}", "DELETE "+base+"/{id}", "POST "+base+"/{id}/restore")
	}
	want = append(want, "GET /organizations/{orgId}/week", "GET /organizations/{orgId}/entries", "GET /organizations/{orgId}/entries/{kind}/{id}/history",
		"GET /organizations/{orgId}/exports/entries.csv", "POST /organizations/{orgId}/registrations",
		"GET /organizations/{orgId}/reports/summary", "GET /organizations/{orgId}/reports/outstanding",
		"GET /organizations/{orgId}/reports/breakdown", "GET /organizations/{orgId}/reports/trip-log",
		"GET /organizations/{orgId}/exports/breakdown.csv", "GET /organizations/{orgId}/exports/trip-log.csv",
		"GET /organizations/{orgId}/annual-hours-targets", "PUT /organizations/{orgId}/annual-hours-targets/{userId}/{year}",
		"DELETE /organizations/{orgId}/annual-hours-targets/{userId}/{year}",
		"GET /organizations/{orgId}/billing", "GET /organizations/{orgId}/billing/selection",
		"POST /organizations/{orgId}/billing/process", "POST /organizations/{orgId}/billing/reopen",
		"GET /organizations/{orgId}/api-tokens", "POST /organizations/{orgId}/api-tokens", "POST /organizations/{orgId}/api-tokens/{id}/revoke")
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("routes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, r := range got {
		if strings.HasPrefix(r, "POST /users") || strings.Contains(r, "membership") {
			t.Fatalf("provisioning route %s", r)
		}
	}
}

func TestRequireWritable(t *testing.T) {
	rec := httptest.NewRecorder()
	if !organization.RequireWritable(rec, organization.Org{}) || rec.Code != 200 || rec.Body.Len() != 0 {
		t.Fatal("active organization refused")
	}
	rec = httptest.NewRecorder()
	if organization.RequireWritable(rec, organization.Org{Archived: true}) {
		t.Fatal("archived organization allowed")
	}
	if rec.Code != 409 || strings.TrimSpace(rec.Body.String()) != `{"error":{"code":"organization_archived","message":"This organization is archived."}}` {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestMethodNotAllowedOnSessionRoutes(t *testing.T) {
	e := newEnv(t, origin)
	expectStatus(t, e.do(req{method: "DELETE", path: "/me"}), 405, "method_not_allowed")
	expectStatus(t, e.do(req{method: "GET", path: "/auth/login"}), 405, "method_not_allowed")
}

// hiddenIDs are the objects a member of the hidden organization owns.
type hiddenIDs struct {
	user, customer, project, workType, route, timeEntry, mileageEntry, token string
}

func seedHidden(t *testing.T, e *env, session, org string) hiddenIDs {
	t.Helper()
	create := func(path, body string) string {
		t.Helper()
		rec := e.do(req{method: "POST", path: "/organizations/" + org + path, body: body, cookie: session,
			header: map[string]string{"Idempotency-Key": "seed-" + path}})
		if rec.Code != 201 {
			t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body)
		}
		m := decode(t, rec)
		if token, ok := m["token"].(map[string]any); ok {
			m = token // a new API token comes with its secret
		}
		return m["id"].(string)
	}
	ids := hiddenIDs{user: decode(t, e.get("/me", session))["id"].(string)}
	ids.customer = create("/customers", `{"name":"Example Customer"}`)
	ids.project = create("/projects", `{"name":"Website maintenance","customer_id":"`+ids.customer+`"}`)
	ids.workType = create("/work-types", `{"name":"Development"}`)
	ids.route = create("/routes", `{"name":"Office","origin":"A","destination":"B","distance_meters":5000}`)
	ids.timeEntry = create("/time-entries", `{"project_id":"`+ids.project+`","work_type_id":"`+ids.workType+`","work_date":"2027-01-15","duration_minutes":60,"description":"Work"}`)
	ids.mileageEntry = create("/mileage-entries", `{"project_id":"`+ids.project+`","work_date":"2027-01-15","distance_meters":1000,"origin":"Office","destination":"Station","purpose":"Visit"}`)
	ids.token = create("/api-tokens", `{"label":"agent","preset":"agent","expires_in_days":90}`)
	return ids
}

// idFor picks the object that a route's {id} stands for, by the segment before it.
func (ids hiddenIDs) idFor(t *testing.T, route string) string {
	t.Helper()
	before, _, found := strings.Cut(route, "/{id}")
	if !found {
		return ""
	}
	resource := before[strings.LastIndex(before, "/")+1:]
	id, ok := map[string]string{
		"customers": ids.customer, "projects": ids.project, "work-types": ids.workType, "routes": ids.route,
		"time-entries": ids.timeEntry, "{kind}": ids.timeEntry, "mileage-entries": ids.mileageEntry, "api-tokens": ids.token,
	}[resource]
	if !ok {
		t.Fatalf("%s: no seeded object for {id}; add one to seedHidden", route)
	}
	return id
}

func TestEveryOrganizationRouteRefusesNonMembers(t *testing.T) {
	e := newEnv(t, origin)
	e.user("bob")
	e.user("carol")
	e.org("Example Company", "example")
	e.org("Hidden Co", "hidden")
	e.add("example", "bob")
	e.add("hidden", "carol")
	bob, carol := e.login("bob"), e.login("carol")
	hidden := carolOrg(t, e, carol)
	ids := seedHidden(t, e, carol, hidden)

	router, _ := newRouter(Deps{Version: "test"})
	checked := 0
	err := chi.Walk(router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.Contains(route, "/organizations/{orgId}") {
			return nil
		}
		path := strings.NewReplacer("{orgId}", hidden, "{id}", ids.idFor(t, route), "{workTypeId}", ids.workType,
			"{userId}", ids.user, "{kind}", "time", "{year}", "2026").Replace(route)
		if strings.Contains(path, "{") {
			t.Fatalf("%s: unfilled parameter in %s", route, path)
		}
		r := req{method: method, path: path, header: map[string]string{}}
		if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
			r.body = "{}"
		}
		// Control: a member reaches the handler. Each request has its own
		// Idempotency-Key, so that a replay cannot hide anything.
		r.cookie, r.header["Idempotency-Key"] = carol, "control-"+method+route
		ctl := e.do(r)
		hasObject := strings.Contains(route, "{id}") || strings.Contains(route, "{workTypeId}") || strings.Contains(route, "{userId}")
		if ctl.Header().Get("X-Timekeepr-Route") == "none" || ctl.Code == http.StatusMethodNotAllowed || (!hasObject && ctl.Code == http.StatusNotFound) {
			t.Errorf("%s %s: control request as a member gave %d %s", method, route, ctl.Code, ctl.Body)
		}
		r.cookie, r.header["Idempotency-Key"] = bob, "isolation-"+method+route
		if rec := e.do(r); rec.Code != http.StatusNotFound || errCode(t, rec) != "not_found" {
			t.Errorf("%s %s: %d %s, want 404 not_found", method, route, rec.Code, rec.Body)
		}
		checked++
		return nil
	})
	e.must(err)
	if checked <= 50 {
		t.Fatalf("checked %d organization routes, want more than 50", checked)
	}

	// The control relies on the router marking a path it does not serve.
	if rec := e.get("/organizations/"+hidden+"/no-such-route", carol); rec.Code != 404 || rec.Header().Get("X-Timekeepr-Route") != "none" {
		t.Fatalf("unknown path: %d %v", rec.Code, rec.Header())
	}
}
