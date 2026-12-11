package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bart-sysf/timekeepr/internal/admin"
	"github.com/bart-sysf/timekeepr/internal/api"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

const password = "correct-horse-example-1"

func TestMain(m *testing.M) {
	auth.SetHashParams(auth.HashParams{Time: 1, MemoryKiB: 64, Threads: 1})
	m.Run()
}

// logBuffer collects log output from the server's goroutines.
type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// env is the organization "example" with alice and bob, and "sample" with
// alice only. The clock is fixed in the past, so a token that works proves
// that its expiry follows the injected clock.
type env struct {
	t              *testing.T
	ctx            context.Context
	db             *database.DB
	admin          *admin.Service
	cat            *catalog.Service
	svc            *entries.Service
	deps           Deps
	server         *httptest.Server
	logs           *logBuffer
	org, other     string
	alice, bob     string
	agent, reports string // alice's token secrets

	customer                      catalog.Customer
	shop, backend                 catalog.Project // billable with a customer; internal
	dev, meet                     catalog.WorkType
	route                         catalog.Route
	otherProject, archivedProject catalog.Project
}

func newEnv(t *testing.T, externalOrigin string) *env {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	clock := func() time.Time { return time.Date(2020, 12, 10, 12, 0, 0, 0, time.UTC) }
	e := &env{t: t, ctx: ctx, db: db, admin: admin.New(db), logs: &logBuffer{}}
	e.admin.Now = clock
	e.cat = &catalog.Service{DB: db, Now: clock}
	e.svc = &entries.Service{DB: db, Now: clock}
	e.deps = Deps{Tokens: &tokens.Service{DB: db, Now: clock, Limits: auth.NewTokenLimiter(clock)}, Orgs: &organization.Service{DB: db}, Catalog: e.cat, Entries: e.svc,
		ExternalOrigin: externalOrigin, Version: "1.2.3",
		Logger: slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	e.server = httptest.NewServer(Handler(e.deps))
	t.Cleanup(e.server.Close)

	for name, id := range map[string]*string{"alice": &e.alice, "bob": &e.bob} {
		_, err = e.admin.CreateUser(ctx, name, strings.ToUpper(name[:1])+name[1:]+" Example", password)
		e.must(err)
		e.must(db.SQL().QueryRow("SELECT id FROM users WHERE username = ?", name).Scan(id))
	}
	e.must(e.admin.CreateOrg(ctx, "Example Studio", "example", "Europe/Amsterdam"))
	e.must(e.admin.CreateOrg(ctx, "Sample Works", "sample", "UTC"))
	for _, m := range [][2]string{{"example", "alice"}, {"example", "bob"}, {"sample", "alice"}} {
		_, err = e.admin.AddMember(ctx, m[0], m[1])
		e.must(err)
	}
	orgs, err := e.deps.Orgs.ListForUser(ctx, e.alice)
	e.must(err)
	for _, o := range orgs {
		if o.Slug == "example" {
			e.org = o.ID
		} else {
			e.other = o.ID
		}
	}

	actor := catalog.Actor{UserID: e.alice, Source: "ui"}
	e.customer, err = e.cat.CreateCustomer(ctx, e.org, actor, catalog.CustomerInput{Name: "Acme Bakery"})
	e.must(err)
	e.shop, err = e.cat.CreateProject(ctx, e.org, actor, catalog.ProjectInput{Name: "Webshop rebuild", CustomerID: &e.customer.ID})
	e.must(err)
	e.backend, err = e.cat.CreateProject(ctx, e.org, actor, catalog.ProjectInput{Name: "Administration"})
	e.must(err)
	old, err := e.cat.CreateProject(ctx, e.org, actor, catalog.ProjectInput{Name: "Old site"})
	e.must(err)
	e.archivedProject, err = e.cat.ArchiveProject(ctx, e.org, old.ID, actor, old.Version)
	e.must(err)
	e.otherProject, err = e.cat.CreateProject(ctx, e.other, actor, catalog.ProjectInput{Name: "Elsewhere"})
	e.must(err)
	e.meet, err = e.cat.CreateWorkType(ctx, e.org, actor, catalog.WorkTypeInput{Name: "meetings"})
	e.must(err)
	e.dev, err = e.cat.CreateWorkType(ctx, e.org, actor, catalog.WorkTypeInput{Name: "Development", Description: "Building things"})
	e.must(err)
	meters := int64(32000)
	e.route, err = e.cat.CreateRoute(ctx, e.org, actor, catalog.RouteInput{Name: "Bakery", Origin: "Studio", Destination: "Acme Bakery",
		DistanceMeters: &meters, DefaultProjectID: &e.shop.ID})
	e.must(err)

	e.agent = e.token("agent").Secret
	e.reports = e.token("agent-reports").Secret
	return e
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	_, err := e.db.SQL().Exec(query, args...)
	e.must(err)
}

func (e *env) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	e.must(e.db.SQL().QueryRow(query, args...).Scan(&n))
	return n
}

func (e *env) token(preset string) tokens.Created {
	e.t.Helper()
	out, err := e.deps.Tokens.Create(e.ctx, e.org, e.alice, preset, preset, 30)
	e.must(err)
	return out
}

// bearer adds the token to every request of the SDK client.
type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

// connect opens an SDK client session with the token.
func (e *env) connect(secret string) *mcp.ClientSession {
	e.t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(e.ctx, &mcp.StreamableClientTransport{Endpoint: e.server.URL + "/mcp", HTTPClient: &http.Client{Transport: bearer(secret)}}, nil)
	e.must(err)
	e.t.Cleanup(func() { _ = session.Close() })
	return session
}

// args are tool arguments.
type args = map[string]any

func (e *env) raw(s *mcp.ClientSession, tool string, in any) *mcp.CallToolResult {
	e.t.Helper()
	res, err := s.CallTool(e.ctx, &mcp.CallToolParams{Name: tool, Arguments: in})
	if err != nil {
		e.t.Fatalf("%s: %v", tool, err)
	}
	return res
}

func text(res *mcp.CallToolResult) string {
	if len(res.Content) != 1 {
		return ""
	}
	c, _ := res.Content[0].(*mcp.TextContent)
	if c == nil {
		return ""
	}
	return c.Text
}

// call runs a tool that must succeed and returns its structured result.
func (e *env) call(s *mcp.ClientSession, tool string, in any) map[string]any {
	e.t.Helper()
	res := e.raw(s, tool, in)
	if res.IsError {
		e.t.Fatalf("%s %v: %s", tool, in, text(res))
	}
	// Decoded again, so that every number is a float64.
	var out map[string]any
	e.must(json.Unmarshal([]byte(e.asJSON(res.StructuredContent)), &out))
	return out
}

// fails runs a tool that must answer the error envelope with code. field is
// "name:code" for validation_failed and empty otherwise.
func (e *env) fails(s *mcp.ClientSession, tool string, in any, code, field string) {
	e.t.Helper()
	res := e.raw(s, tool, in)
	if !res.IsError {
		e.t.Errorf("%s %v: succeeded, want %s", tool, in, code)
		return
	}
	var envelope struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Fields  []struct{ Field, Code string }
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(text(res)), &envelope); err != nil {
		e.t.Errorf("%s %v: no envelope: %s", tool, in, text(res))
		return
	}
	got := ""
	if len(envelope.Error.Fields) == 1 {
		got = envelope.Error.Fields[0].Field + ":" + envelope.Error.Fields[0].Code
	}
	if envelope.Error.Code != code || got != field || envelope.Error.Message == "" {
		e.t.Errorf("%s %v: %s, want %s %s", tool, in, text(res), code, field)
	}
	structured, err := json.Marshal(res.StructuredContent)
	e.must(err)
	if !strings.Contains(string(structured), `"code":"`+code+`"`) {
		e.t.Errorf("%s: structured %s", tool, structured)
	}
}

// schemaFails runs a tool whose arguments the SDK refuses before the handler.
func (e *env) schemaFails(s *mcp.ClientSession, tool string, in any) {
	e.t.Helper()
	res := e.raw(s, tool, in)
	if !res.IsError || !strings.HasPrefix(text(res), `validating "arguments":`) {
		e.t.Errorf("%s %v: %v %s", tool, in, res.IsError, text(res))
	}
}

// with copies base and applies changes; a nil value removes the argument.
func with(base args, changes args) args {
	out := args{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range changes {
		if v == nil {
			delete(out, k)
		} else {
			out[k] = v
		}
	}
	return out
}

func (e *env) timeArgs(changes args) args {
	return with(args{"project_id": e.shop.ID, "work_type_id": e.dev.ID, "work_date": "2020-12-09", "duration_minutes": 150,
		"description": "Checkout flow", "idempotency_key": "time-1"}, changes)
}

func (e *env) mileageArgs(changes args) args {
	return with(args{"project_id": e.backend.ID, "work_date": "2020-12-09", "distance_meters": 64000, "origin": "Studio",
		"destination": "Notary", "purpose": "Sign papers", "idempotency_key": "trip-1"}, changes)
}

func (e *env) workArgs(key string) args {
	part := func(a args) args { return with(a, args{"idempotency_key": nil}) }
	return args{"time": part(e.timeArgs(args{"billable": "billable"})),
		"mileage":         part(e.mileageArgs(args{"billable": "non_billable", "return_trip": true})),
		"idempotency_key": key}
}

// asJSON renders a value for substring checks.
func (e *env) asJSON(v any) string {
	e.t.Helper()
	raw, err := json.Marshal(v)
	e.must(err)
	return string(raw)
}

func field(v any, path ...string) any {
	for _, p := range path {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[p]
	}
	return v
}

const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"1"}}}`

// request is one raw call of the endpoint. A header with an empty value is
// removed.
type request struct {
	method, host, body string
	header             http.Header
}

func (e *env) send(r request) (*http.Response, string) {
	e.t.Helper()
	if r.method == "" {
		r.method = http.MethodPost
	}
	if r.body == "" && r.method == http.MethodPost {
		r.body = initialize
	}
	req, err := http.NewRequest(r.method, e.server.URL+"/mcp", strings.NewReader(r.body))
	e.must(err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range r.header {
		req.Header[k] = v
	}
	if r.host != "" {
		req.Host = r.host
	}
	res, err := http.DefaultClient.Do(req)
	e.must(err)
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	e.must(err)
	return res, string(body)
}

func auth1(secret string) http.Header { return http.Header{"Authorization": {"Bearer " + secret}} }

// rest reads the organization's REST API with the token, over the same
// services as the MCP endpoint.
func (e *env) rest(path, secret string) string {
	e.t.Helper()
	router := api.Router(api.Deps{Version: "test", Orgs: e.deps.Orgs, Catalog: e.cat, Entries: e.svc, Tokens: e.deps.Tokens, Logger: e.deps.Logger})
	req := httptest.NewRequest(http.MethodGet, "/organizations/"+e.org+path, nil)
	req.Header.Set("Authorization", "Bearer "+secret)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		e.t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	return rec.Body.String()
}
