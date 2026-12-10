package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"testing"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

func TestMCPHostAndOrigin(t *testing.T) {
	const origin = "https://timekeepr.example.com"
	e := newEnv(t, origin)
	// The test server listens on 127.0.0.1, as behind a host-local proxy.
	for _, tc := range []struct {
		host, origin, site string
		status             int
		code               string
	}{
		{"timekeepr.example.com", "", "", 200, ""},
		{"timekeepr.example.com:443", "", "", 200, ""},
		{"TimeKeepr.Example.com", origin, "same-origin", 200, ""},
		{"evil.example", "", "", 403, "forbidden_host"},
		{"localhost", "", "", 403, "forbidden_host"},
		{"timekeepr.example.com.evil.example", "", "", 403, "forbidden_host"},
		{"timekeepr.example.com", "https://evil.example", "", 403, "cross_origin"},
		{"timekeepr.example.com", "", "cross-site", 403, "cross_origin"},
		{"timekeepr.example.com", "http://timekeepr.example.com", "", 403, "cross_origin"},
	} {
		header := auth1(e.agent)
		if tc.origin != "" {
			header.Set("Origin", tc.origin)
		}
		if tc.site != "" {
			header.Set("Sec-Fetch-Site", tc.site)
		}
		res, body := e.send(request{host: tc.host, header: header})
		if res.StatusCode != tc.status || (tc.code != "" && !strings.Contains(body, `"code":"`+tc.code+`"`)) {
			t.Errorf("%+v: %d %s", tc, res.StatusCode, body)
		}
	}
	// The host is checked before the token.
	if res, body := e.send(request{host: "evil.example"}); res.StatusCode != 403 || !strings.Contains(body, "Host not allowed.") {
		t.Error(res.StatusCode, body)
	}

	dev := newEnv(t, "")
	for host, status := range map[string]int{"localhost": 200, "localhost:8080": 200, "127.0.0.1:1": 200, "[::1]": 200, "[::1]:80": 200,
		"timekeepr.example.com": 403, "127.0.0.2": 403} {
		if res, body := dev.send(request{host: host, header: auth1(dev.agent)}); res.StatusCode != status {
			t.Errorf("%s: %d %s", host, res.StatusCode, body)
		}
	}
}

func TestMCPAuth(t *testing.T) {
	e := newEnv(t, "")
	unknown := "tkr_" + strings.Repeat("A", 43)
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for name, tc := range map[string]struct {
		header    http.Header
		body      string
		challenge string
	}{
		"missing":      {nil, "", ""},
		"list":         {nil, list, ""},
		"other scheme": {http.Header{"Authorization": {"Basic abc"}}, "", ""},
		"unknown":      {auth1(unknown), "", `Bearer error="invalid_token"`},
		"two headers":  {http.Header{"Authorization": {"Bearer " + e.agent, "Bearer " + e.agent}}, "", `Bearer error="invalid_token"`},
	} {
		res, body := e.send(request{header: tc.header, body: tc.body})
		if res.StatusCode != 401 || res.Header.Get("WWW-Authenticate") != tc.challenge || strings.Contains(body, "{") {
			t.Errorf("%s: %d %q %s", name, res.StatusCode, res.Header.Get("WWW-Authenticate"), body)
		}
	}
	for _, method := range []string{"GET", "DELETE"} {
		if res, _ := e.send(request{method: method}); res.StatusCode != 401 {
			t.Errorf("%s without a token: %d", method, res.StatusCode)
		}
		res, _ := e.send(request{method: method, header: auth1(e.agent)})
		if res.StatusCode != 405 || res.Header.Get("Allow") != "POST" {
			t.Errorf("%s: %d %q", method, res.StatusCode, res.Header.Get("Allow"))
		}
	}

	// The token was made under a fixed clock in the past and works.
	for _, body := range []string{initialize, list} {
		res, got := e.send(request{header: auth1(e.agent), body: body})
		if res.StatusCode != 200 || res.Header.Get("Mcp-Session-Id") != "" || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
			t.Errorf("%d %q %s", res.StatusCode, res.Header.Get("Mcp-Session-Id"), got)
		}
		// Without an initialize first, as in the integration guide's example.
		if body == list && !strings.Contains(got, `"name":"register_work"`) {
			t.Error(got)
		}
	}

	header := auth1(e.agent)
	header.Set("Cookie", "timekeepr_session=anything")
	if res, body := e.send(request{header: header}); res.StatusCode != 400 || !strings.Contains(body, `"code":"invalid_request"`) ||
		!strings.Contains(body, "Send either a session cookie or a bearer token, not both.") {
		t.Error(res.StatusCode, body)
	}
	if res, _ := e.send(request{header: http.Header{"Cookie": {"timekeepr_session=anything"}}}); res.StatusCode != 401 {
		t.Error("a session cookie authenticated", res.StatusCode)
	}

	if res, _ := e.send(request{header: auth1(e.agent), body: `{"x":"` + strings.Repeat("a", 64<<10) + `"}`}); res.StatusCode != 413 {
		t.Error("large body", res.StatusCode)
	}

	created := e.token("agent")
	_, err := e.deps.Tokens.Revoke(e.ctx, e.org, e.alice, created.Token.ID)
	e.must(err)
	if res, _ := e.send(request{header: auth1(created.Secret)}); res.StatusCode != 401 {
		t.Error("revoked", res.StatusCode)
	}
	_, err = e.admin.RemoveMember(e.ctx, "example", "alice")
	e.must(err)
	if res, _ := e.send(request{header: auth1(e.agent)}); res.StatusCode != 401 {
		t.Error("removed member", res.StatusCode)
	}

	// An unexpected failure keeps its cause to the log.
	e.exec("ALTER TABLE api_tokens RENAME TO api_tokens_gone")
	res, body := e.send(request{header: auth1(unknown)})
	if res.StatusCode != 500 || body != "internal error\n" || !strings.Contains(e.logs.String(), "no such table") {
		t.Errorf("%d %q %s", res.StatusCode, body, e.logs)
	}
}

func TestMCPVerifierSetsNoExpiration(t *testing.T) {
	e := newEnv(t, "")
	req, err := http.NewRequest("POST", "/mcp", nil)
	e.must(err)
	req.Header.Set("Authorization", "Bearer "+e.agent)
	info, err := e.deps.verify(e.ctx, e.agent, req)
	e.must(err)
	p, ok := info.Extra["principal"].(auth.Principal)
	if !ok || !info.Expiration.IsZero() || info.UserID != p.TokenID || p.UserID != e.alice || p.TokenOrgID != e.org {
		t.Errorf("%+v", info)
	}
	_, err = e.deps.verify(e.ctx, "nope", req)
	if !errors.Is(err, sdkauth.ErrInvalidToken) {
		t.Error(err)
	}
}

func TestMCPBeginFailsClosed(t *testing.T) {
	e := newEnv(t, "")
	request := func(extra map[string]any) *mcp.CallToolRequest {
		return &mcp.CallToolRequest{Extra: &mcp.RequestExtra{TokenInfo: &sdkauth.TokenInfo{Extra: extra}}}
	}
	for name, req := range map[string]*mcp.CallToolRequest{
		"no extra":        {},
		"no token info":   {Extra: &mcp.RequestExtra{}},
		"no principal":    request(nil),
		"wrong type":      request(map[string]any{"principal": "alice"}),
		"session":         request(map[string]any{"principal": auth.Principal{UserID: e.alice, SessionID: "s"}}),
		"empty principal": request(map[string]any{"principal": auth.Principal{}}),
	} {
		_, err := e.deps.begin(context.Background(), req)
		if err == nil || toolErrorCode(t, e, err) != "internal_error" {
			t.Errorf("%s: %v", name, err)
		}
	}

	// A lost membership is not_found, even for a principal that authenticated before it.
	p := auth.Principal{UserID: e.bob, TokenID: ids.New(), TokenOrgID: e.other, Preset: "agent-reports"}
	_, err := e.deps.begin(e.ctx, request(map[string]any{"principal": p}))
	if err == nil || toolErrorCode(t, e, err) != "not_found" {
		t.Error(err)
	}
	p.TokenOrgID = e.org
	c, err := e.deps.begin(e.ctx, request(map[string]any{"principal": p}))
	e.must(err)
	if c.org.ID != e.org || c.actor.UserID != e.bob || c.actor.Source != "mcp" || c.actor.TokenID != p.TokenID || !c.actor.ReadAll || c.acc.OwnerID != "" {
		t.Errorf("%+v", c)
	}
	p.Preset = "something else"
	c, err = e.deps.begin(e.ctx, request(map[string]any{"principal": p}))
	e.must(err)
	if c.actor.ReadAll || c.acc.OwnerID != e.bob {
		t.Errorf("%+v", c)
	}
}

func toolErrorCode(t *testing.T, e *env, err error) string {
	t.Helper()
	var out struct {
		Error struct{ Code string }
	}
	if err := json.Unmarshal([]byte(text(toolError(e.deps.Logger, "test", err))), &out); err != nil {
		t.Fatal(err)
	}
	return out.Error.Code
}

func TestMCPOrgAndPresets(t *testing.T) {
	e := newEnv(t, "")
	agent, reports := e.connect(e.agent), e.connect(e.reports)
	entry := e.call(agent, "register_time", e.timeArgs(nil))["entry"]
	if field(entry, "source") != "mcp" || field(entry, "user", "id") != e.alice {
		t.Errorf("%v", entry)
	}
	if n := e.count("SELECT count(*) FROM audit_events WHERE source = 'mcp' AND token_id IS NOT NULL AND resource_type = 'time_entry'"); n != 1 {
		t.Error("audit events", n)
	}

	// Bob's entry is invisible to the agent preset and read-only to agent-reports.
	e.exec("UPDATE time_entries SET user_id = ?", e.bob)
	id := field(entry, "id")
	update := args{"id": id, "version": 1, "description": "Changed"}
	e.fails(agent, "update_time_entry", update, "not_found", "")
	e.fails(reports, "update_time_entry", update, "forbidden", "")
	search := args{"date_from": "2020-12-01", "date_to": "2020-12-31"}
	if got := e.call(agent, "search_entries", search); field(got, "totals", "count") != float64(0) {
		t.Errorf("%v", got)
	}
	if got := e.call(reports, "search_entries", search); field(got, "totals", "count") != float64(1) {
		t.Errorf("%v", got)
	}

	// An archived organization is read-only.
	_, err := e.admin.SetArchived(e.ctx, "example", true)
	e.must(err)
	for tool, in := range map[string]args{
		"register_time": e.timeArgs(nil), "register_mileage": e.mileageArgs(nil), "register_work": e.workArgs("w"),
		"update_time_entry": update, "update_mileage_entry": {"id": id, "version": 1, "purpose": "x"},
	} {
		e.fails(agent, tool, in, "organization_archived", "")
	}
	orgs := e.call(agent, "list_organizations", nil)
	if got := e.asJSON(orgs); !strings.Contains(got, `"archived":true`) {
		t.Error(got)
	}
	e.call(reports, "search_entries", search)
}

func TestMCPToolList(t *testing.T) {
	e := newEnv(t, "")
	session := e.connect(e.agent)
	init := session.InitializeResult()
	if init.ServerInfo.Name != "timekeepr" || init.ServerInfo.Title != "TimeKeepr" || init.ServerInfo.Version != "1.2.3" || init.Instructions != instructions {
		t.Errorf("%+v %q", init.ServerInfo, init.Instructions)
	}
	res, err := session.ListTools(e.ctx, nil)
	e.must(err)

	type tool struct {
		description string
		readOnly    bool
		required    string
	}
	want := map[string]tool{
		"list_organizations":   {"The organization this token works in, with its timezone and today's date.", true, ""},
		"list_customers":       {"Active customers.", true, ""},
		"list_projects":        {"Active projects with their billability defaults, optionally for one customer (`none` for internal projects).", true, ""},
		"list_work_types":      {"Active work types; with project_id, each one's effective time billability on that project.", true, ""},
		"list_routes":          {"Active frequent routes with one-way distances in meters.", true, ""},
		"register_time":        {"Register a time entry for the token owner by duration or start and end time.", false, "description idempotency_key project_id work_date work_type_id"},
		"register_mileage":     {"Register a business trip for the token owner, optionally from a route.", false, "idempotency_key purpose work_date"},
		"register_work":        {"Register a time entry and a trip together; both are created or neither.", false, "idempotency_key mileage time"},
		"search_entries":       {"Find entries by text within a date range of at most 366 days.", true, "date_from date_to"},
		"update_time_entry":    {"Correct an unprocessed time entry by ID and expected version.", false, "id version"},
		"update_mileage_entry": {"Correct an unprocessed mileage entry by ID and expected version.", false, "id version"},
		"get_summary":          {"Time and mileage totals for a period, with billable and processed splits per project.", true, "date_from date_to"},
		"get_unprocessed_work": {"Billable work not yet processed, all dates, per project.", true, ""},
	}
	if len(res.Tools) != len(want) {
		t.Errorf("%d tools", len(res.Tools))
	}
	schemas := map[string]map[string]any{}
	for _, got := range res.Tools {
		w, ok := want[got.Name]
		if !ok {
			t.Error("unexpected tool", got.Name)
			continue
		}
		schema := got.InputSchema.(map[string]any)
		schemas[got.Name] = schema
		var required []string
		for _, r := range anySlice(schema["required"]) {
			required = append(required, r.(string))
		}
		sort.Strings(required)
		if got.Description != w.description || strings.Join(required, " ") != w.required || schema["type"] != "object" ||
			schema["additionalProperties"] != false || got.OutputSchema == nil {
			t.Errorf("%s: %q required %v", got.Name, got.Description, required)
		}
		a := got.Annotations
		if a == nil || a.ReadOnlyHint != w.readOnly || a.OpenWorldHint == nil || *a.OpenWorldHint || a.IdempotentHint ||
			(!w.readOnly && (a.DestructiveHint == nil || *a.DestructiveHint)) {
			t.Errorf("%s: annotations %+v", got.Name, a)
		}
		described(t, got.Name, schema)
	}

	create, update := `["billable","non_billable"]`, `["billable","non_billable","default"]`
	for path, enum := range map[string]string{
		"register_time/billable": create, "register_mileage/billable": create, "register_work/time/billable": create,
		"register_work/mileage/billable": create, "update_time_entry/billable": update, "update_mileage_entry/billable": update,
	} {
		parts := strings.Split(path, "/")
		var at any = schemas[parts[0]]
		for _, p := range parts[1:] {
			at = field(at, "properties", p)
		}
		if got := e.asJSON(field(at, "enum")); got != enum {
			t.Errorf("%s: %s", path, got)
		}
	}
	for _, part := range []string{"time", "mileage"} {
		if _, ok := field(schemas["register_work"], "properties", part, "properties", "idempotency_key").(map[string]any); ok {
			t.Error(part, "has its own key")
		}
	}
	for _, name := range []string{"register_time", "register_mileage", "update_time_entry", "update_mileage_entry"} {
		if field(schemas[name], "properties", "user_id") != nil {
			t.Error(name, "takes a user_id")
		}
	}
}

func anySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// described fails for a property without a description, nested ones included.
func described(t *testing.T, path string, schema map[string]any) {
	t.Helper()
	properties, _ := schema["properties"].(map[string]any)
	for name, v := range properties {
		p := v.(map[string]any)
		if d, _ := p["description"].(string); d == "" {
			t.Errorf("%s.%s has no description", path, name)
		}
		described(t, path+"."+name, p)
	}
}

func TestMCPCatalogTools(t *testing.T) {
	e := newEnv(t, "")
	s := e.connect(e.agent)
	check := func(tool string, in args, want string) {
		t.Helper()
		got := e.asJSON(e.call(s, tool, in))
		var a, b any
		e.must(json.Unmarshal([]byte(want), &a))
		e.must(json.Unmarshal([]byte(got), &b))
		if e.asJSON(a) != e.asJSON(b) {
			t.Errorf("%s %v:\ngot  %s\nwant %s", tool, in, got, want)
		}
	}
	check("list_organizations", nil, fmt.Sprintf(
		`{"organizations":[{"id":%q,"name":"Example Studio","slug":"example","timezone":"Europe/Amsterdam","archived":false,"today":"2020-12-10"}]}`, e.org))
	check("list_customers", nil, fmt.Sprintf(`{"customers":[{"id":%q,"name":"Acme Bakery"}]}`, e.customer.ID))

	backend := fmt.Sprintf(`{"id":%q,"name":"Administration","customer":null,"time_billable_default":false,"mileage_billable_default":false}`, e.backend.ID)
	shop := fmt.Sprintf(`{"id":%q,"name":"Webshop rebuild","customer":{"id":%q,"name":"Acme Bakery"},"time_billable_default":true,"mileage_billable_default":true}`,
		e.shop.ID, e.customer.ID)
	check("list_projects", nil, `{"projects":[`+backend+`,`+shop+`]}`)
	check("list_projects", args{"customer_id": "none"}, `{"projects":[`+backend+`]}`)
	check("list_projects", args{"customer_id": e.customer.ID}, `{"projects":[`+shop+`]}`)
	check("list_projects", args{"customer_id": ids.New()}, `{"projects":[]}`)
	for _, bad := range []string{"", "acme"} {
		e.fails(s, "list_projects", args{"customer_id": bad}, "validation_failed", "customer_id:invalid")
	}

	workTypes := func(dev, meet string) string {
		return fmt.Sprintf(`{"work_types":[{"id":%q,"name":"Development","description":"Building things"%s},{"id":%q,"name":"meetings","description":""%s}]}`,
			e.dev.ID, dev, e.meet.ID, meet)
	}
	check("list_work_types", nil, workTypes("", ""))
	check("list_work_types", args{"project_id": e.shop.ID}, workTypes(`,"effective_billable":true`, `,"effective_billable":true`))
	check("list_work_types", args{"project_id": e.backend.ID}, workTypes(`,"effective_billable":false`, `,"effective_billable":false`))
	for _, id := range []string{e.archivedProject.ID, e.otherProject.ID, ids.New(), "nope"} {
		e.fails(s, "list_work_types", args{"project_id": id}, "not_found", "")
	}

	check("list_routes", nil, fmt.Sprintf(
		`{"routes":[{"id":%q,"name":"Bakery","origin":"Studio","destination":"Acme Bakery","distance_meters":32000,"default_project":{"id":%q,"name":"Webshop rebuild"}}]}`,
		e.route.ID, e.shop.ID))

	// Lists are complete beyond one page of the catalog service.
	for i := range 501 {
		e.exec(`INSERT INTO customers (id, organization_id, name, name_key, notes, version, created_at, updated_at, created_by, updated_by, created_source, updated_source)
			SELECT ?, organization_id, ?, ?, notes, 1, created_at, updated_at, created_by, updated_by, created_source, updated_source FROM customers WHERE id = ?`,
			ids.New(), fmt.Sprintf("c%03d", i), fmt.Sprintf("c%03d", i), e.customer.ID)
	}
	if got := anySlice(e.call(s, "list_customers", nil)["customers"]); len(got) != 502 {
		t.Error("customers", len(got))
	}
}

func TestMCPRegisterTools(t *testing.T) {
	e := newEnv(t, "")
	s := e.connect(e.agent)

	got := e.call(s, "register_time", e.timeArgs(nil))
	entry := got["entry"]
	if got["replayed"] != false || field(entry, "duration_minutes") != float64(150) || field(entry, "is_billable") != true ||
		field(entry, "billable_override") != nil || field(entry, "state") != "unprocessed" || field(entry, "version") != float64(1) ||
		field(entry, "work_date") != "2020-12-09" || field(entry, "timing") != nil || field(entry, "id") == "" {
		t.Errorf("%v", got)
	}
	got = e.call(s, "register_time", e.timeArgs(args{"duration_minutes": nil, "start_time": "22:00", "end_time": "00:30", "end_next_day": true,
		"billable": "non_billable", "idempotency_key": "time-2"}))
	if field(got, "entry", "duration_minutes") != float64(150) || field(got, "entry", "timing", "timezone") != "Europe/Amsterdam" ||
		field(got, "entry", "billable_override") != false || field(got, "entry", "state") != "non_billable" {
		t.Errorf("%v", got)
	}
	got = e.call(s, "register_time", e.timeArgs(args{"project_id": e.backend.ID, "billable": "billable", "idempotency_key": "time-3"}))
	if field(got, "entry", "billable_override") != true || field(got, "entry", "is_billable") != true {
		t.Errorf("%v", got)
	}

	// A route fills origin, destination and project and doubles only its own distance.
	trip := args{"route_id": e.route.ID, "work_date": "2020-12-09", "return_trip": true, "purpose": "Delivery", "idempotency_key": "trip-r"}
	got = e.call(s, "register_mileage", trip)
	if field(got, "entry", "distance_meters") != float64(64000) || field(got, "entry", "origin") != "Studio" ||
		field(got, "entry", "project", "id") != e.shop.ID || field(got, "entry", "return_trip") != true {
		t.Errorf("%v", got)
	}
	got = e.call(s, "register_mileage", with(trip, args{"distance_meters": 70000, "idempotency_key": "trip-d"}))
	if field(got, "entry", "distance_meters") != float64(70000) {
		t.Errorf("%v", got)
	}

	got = e.call(s, "register_work", e.workArgs("work-1"))
	if got["replayed"] != false || field(got, "time_entry", "is_billable") != true || field(got, "mileage_entry", "is_billable") != false ||
		field(got, "mileage_entry", "distance_meters") != float64(64000) || field(got, "mileage_entry", "return_trip") != true {
		t.Errorf("%v", got)
	}

	// A failure in either part creates neither.
	before := e.count("SELECT count(*) FROM time_entries")
	bad := e.workArgs("work-2")
	bad["mileage"].(args)["distance_meters"] = 0
	e.fails(s, "register_work", bad, "validation_failed", "mileage.distance_meters:range")
	bad = e.workArgs("work-3")
	bad["time"].(args)["description"] = " "
	e.fails(s, "register_work", bad, "validation_failed", "time.description:required")
	if n := e.count("SELECT count(*) FROM time_entries"); n != before {
		t.Error("partial registration", n)
	}

	e.fails(s, "register_time", e.timeArgs(args{"duration_minutes": nil, "idempotency_key": "v1"}), "validation_failed", "duration_minutes:required")
	e.fails(s, "register_mileage", e.mileageArgs(args{"project_id": nil, "idempotency_key": "v2"}), "validation_failed", "project_id:required")
	e.schemaFails(s, "register_time", e.timeArgs(args{"user_id": e.bob}))
	e.schemaFails(s, "register_time", e.timeArgs(args{"billable": "maybe"}))
	e.schemaFails(s, "register_time", e.timeArgs(args{"description": nil}))
	e.schemaFails(s, "register_work", args{"time": e.workArgs("x")["time"], "idempotency_key": "x"})
}

func TestMCPSearch(t *testing.T) {
	e := newEnv(t, "")
	s := e.connect(e.agent)
	e.call(s, "register_time", e.timeArgs(args{"work_date": "2020-12-01"}))
	e.call(s, "register_time", e.timeArgs(args{"work_date": "2020-12-03", "description": "Invoice export", "idempotency_key": "t2"}))
	e.call(s, "register_mileage", e.mileageArgs(args{"work_date": "2020-12-02"}))

	december := args{"date_from": "2020-12-01", "date_to": "2020-12-31"}
	dates := func(got map[string]any) string {
		var out []string
		for _, item := range anySlice(got["items"]) {
			out = append(out, field(item, "work_date").(string)[8:]+field(item, "kind").(string)[:1])
		}
		return strings.Join(out, " ")
	}
	got := e.call(s, "search_entries", december)
	if dates(got) != "03t 02m 01t" || got["next_offset"] != nil || field(got, "totals", "time_minutes") != float64(300) ||
		field(got, "totals", "mileage_meters") != float64(64000) {
		t.Errorf("%v", got)
	}
	got = e.call(s, "search_entries", with(december, args{"limit": 1, "offset": 1}))
	if dates(got) != "02m" || got["next_offset"] != float64(2) || field(got, "totals", "count") != float64(3) {
		t.Errorf("%v", got)
	}
	for _, tc := range []struct {
		in   args
		want string
	}{
		{args{"kind": "mileage"}, "02m"},
		{args{"query": " invoice "}, "03t"},
		{args{"user_id": e.alice}, "03t 02m 01t"},
		{args{"query": strings.Repeat("é", 100)}, ""},
		{args{"limit": 100}, "03t 02m 01t"},
	} {
		if got := dates(e.call(s, "search_entries", with(december, tc.in))); got != tc.want {
			t.Errorf("%v: %q", tc.in, got)
		}
	}
	for _, period := range [][2]string{{"2026-01-01", "2026-12-31"}, {"2026-01-01", "2027-01-01"}, {"2028-01-01", "2028-12-31"}} {
		e.call(s, "search_entries", args{"date_from": period[0], "date_to": period[1]})
	}
	for _, tc := range []struct {
		in    args
		field string
	}{
		{args{"date_from": "1999-01-01"}, "date_from:invalid"},
		{args{"date_to": "31-12-2020"}, "date_to:invalid"},
		{args{"date_to": "2020-11-30"}, "date_to:before_start"},
		{args{"date_from": "2026-01-01", "date_to": "2027-01-02"}, "date_to:range"},
		{args{"kind": "travel"}, "kind:invalid"},
		{args{"user_id": "alice"}, "user_id:invalid"},
		{args{"limit": 0}, "limit:range"},
		{args{"limit": 101}, "limit:range"},
		{args{"offset": -1}, "offset:range"},
		{args{"query": strings.Repeat("a", 101)}, "query:range"},
	} {
		e.fails(s, "search_entries", with(december, tc.in), "validation_failed", tc.field)
	}
	e.fails(s, "search_entries", with(december, args{"user_id": e.bob}), "forbidden", "")
	e.schemaFails(s, "search_entries", args{"date_from": "2020-12-01"})
	e.call(e.connect(e.reports), "search_entries", with(december, args{"user_id": e.bob}))
}

func TestMCPUpdateTools(t *testing.T) {
	e := newEnv(t, "")
	s := e.connect(e.agent)
	created := e.call(s, "register_time", e.timeArgs(args{"billable": "non_billable"}))
	id := field(created, "entry", "id").(string)

	got := e.call(s, "update_time_entry", args{"id": id, "version": 1, "duration_minutes": 90, "description": "Checkout fixes"})
	if field(got, "entry", "duration_minutes") != float64(90) || field(got, "entry", "billable_override") != false ||
		field(got, "entry", "work_date") != "2020-12-09" || field(got, "entry", "version") != float64(2) {
		t.Errorf("%v", got)
	}
	got = e.call(s, "update_time_entry", args{"id": id, "version": 2, "billable": "default"})
	if field(got, "entry", "billable_override") != nil || field(got, "entry", "is_billable") != true {
		t.Errorf("default keeps an override: %v", got)
	}
	got = e.call(s, "update_time_entry", args{"id": id, "version": 3, "billable": "billable", "start_time": "09:00", "end_time": "10:00",
		"project_id": e.backend.ID, "work_type_id": e.meet.ID, "work_date": "2020-12-08"})
	if field(got, "entry", "billable_override") != true || field(got, "entry", "duration_minutes") != float64(60) ||
		field(got, "entry", "project", "id") != e.backend.ID || field(got, "entry", "work_type", "id") != e.meet.ID {
		t.Errorf("%v", got)
	}

	e.fails(s, "update_time_entry", args{"id": id, "version": 1, "description": "Late"}, "version_conflict", "")
	e.fails(s, "update_time_entry", args{"id": id, "version": 4}, "validation_failed", "id:empty")
	e.fails(s, "update_time_entry", args{"id": ids.New(), "version": 1, "description": "x"}, "not_found", "")
	e.fails(s, "update_time_entry", args{"id": id, "version": 4, "project_id": e.otherProject.ID}, "validation_failed", "project_id:unavailable")
	e.schemaFails(s, "update_time_entry", args{"id": id, "description": "x"})

	trip := e.call(s, "register_mileage", e.mileageArgs(args{"billable": "billable"}))
	tripID := field(trip, "entry", "id").(string)
	got = e.call(s, "update_mileage_entry", args{"id": tripID, "version": 1, "distance_meters": 70000, "return_trip": true, "origin": "Home",
		"destination": "Office", "purpose": "Filing", "work_date": "2020-12-07", "project_id": e.shop.ID, "billable": "default"})
	if field(got, "entry", "distance_meters") != float64(70000) || field(got, "entry", "billable_override") != nil ||
		field(got, "entry", "is_billable") != true || field(got, "entry", "origin") != "Home" || field(got, "entry", "purpose") != "Filing" {
		t.Errorf("%v", got)
	}
	e.fails(s, "update_mileage_entry", args{"id": tripID, "version": 2}, "validation_failed", "id:empty")
	e.fails(s, "update_mileage_entry", args{"id": id, "version": 4, "purpose": "x"}, "not_found", "")

	e.exec("UPDATE mileage_entries SET processed_at = '2020-12-10T00:00:00.000Z', processed_by = user_id")
	e.fails(s, "update_mileage_entry", args{"id": tripID, "version": 2, "purpose": "x"}, "entry_processed", "")
}

func TestMCPReportTools(t *testing.T) {
	e := newEnv(t, "")
	agent, reports := e.connect(e.agent), e.connect(e.reports)
	e.call(agent, "register_work", e.workArgs("w1"))
	december := args{"date_from": "2020-12-01", "date_to": "2020-12-31"}

	got := e.call(agent, "get_summary", december)
	if got["user_id"] != e.alice || field(got, "time", "billable_minutes") != float64(150) || field(got, "mileage", "non_billable_meters") != float64(64000) ||
		len(anySlice(got["by_project"])) != 2 {
		t.Errorf("%v", got)
	}
	if got := e.call(reports, "get_summary", december); got["user_id"] != nil {
		t.Errorf("%v", got)
	}
	got = e.call(agent, "get_unprocessed_work", nil)
	if got["user_id"] != e.alice || got["time_minutes"] != float64(150) || got["mileage_meters"] != float64(0) || got["oldest_work_date"] != "2020-12-09" {
		t.Errorf("%v", got)
	}
	got = e.call(reports, "get_unprocessed_work", args{"user_id": e.bob})
	if got["user_id"] != e.bob || got["oldest_work_date"] != nil || len(anySlice(got["by_project"])) != 0 {
		t.Errorf("%v", got)
	}
	e.fails(agent, "get_summary", with(december, args{"user_id": e.bob}), "forbidden", "")
	e.fails(agent, "get_unprocessed_work", args{"user_id": e.bob}, "forbidden", "")
	e.fails(agent, "get_unprocessed_work", args{"user_id": "x"}, "validation_failed", "user_id:invalid")
	e.fails(agent, "get_summary", with(december, args{"user_id": "x"}), "validation_failed", "user_id:invalid")
	e.fails(agent, "get_summary", args{"date_from": "2020-12-01", "date_to": "2022-01-01"}, "validation_failed", "date_to:range")
	e.schemaFails(agent, "get_summary", args{"date_from": "2020-12-01"})
}

func TestMCPIdempotency(t *testing.T) {
	e := newEnv(t, "")
	s := e.connect(e.agent)
	for _, tc := range []struct {
		tool, table string
		in          args
		ids         []string
	}{
		{"register_time", "time_entries", e.timeArgs(args{"idempotency_key": "same"}), []string{"entry"}},
		{"register_mileage", "mileage_entries", e.mileageArgs(args{"idempotency_key": "same"}), []string{"entry"}},
		{"register_work", "time_entries", e.workArgs("same"), []string{"time_entry", "mileage_entry"}},
	} {
		first := e.call(s, tc.tool, tc.in)
		rows := e.count("SELECT count(*) FROM " + tc.table)
		// A map marshals its keys in order; raw JSON in another order is the same request.
		reordered := json.RawMessage(reverseKeys(t, tc.in))
		for _, again := range []any{tc.in, reordered} {
			replay := e.call(s, tc.tool, again)
			if replay["replayed"] != true || first["replayed"] != false {
				t.Errorf("%s: replayed %v then %v", tc.tool, first["replayed"], replay["replayed"])
			}
			for _, name := range tc.ids {
				if e.asJSON(replay[name]) != e.asJSON(first[name]) {
					t.Errorf("%s: %v, first %v", tc.tool, replay[name], first[name])
				}
			}
		}
		if n := e.count("SELECT count(*) FROM " + tc.table); n != rows {
			t.Errorf("%s: %d rows, want %d", tc.tool, n, rows)
		}
		var changed args
		if tc.tool == "register_work" {
			changed = e.workArgs("same")
			changed["time"].(args)["duration_minutes"] = 151
		} else {
			changed = with(tc.in, args{"work_date": "2020-12-08"})
		}
		e.fails(s, tc.tool, changed, "idempotency_key_reused", "")
		e.schemaFails(s, tc.tool, with(tc.in, args{"idempotency_key": nil}))
		for key, code := range map[string]string{"": "required", "with space": "invalid", "é": "invalid", strings.Repeat("k", 256): "invalid"} {
			e.fails(s, tc.tool, with(tc.in, args{"idempotency_key": key}), "validation_failed", "idempotency_key:"+code)
		}
	}
	// A key belongs to its token.
	if got := e.call(e.connect(e.reports), "register_time", e.timeArgs(args{"idempotency_key": "same"})); got["replayed"] != false {
		t.Error("another token replayed", got)
	}
	e.call(s, "register_time", e.timeArgs(args{"idempotency_key": strings.Repeat("k", 255)}))
}

// reverseKeys renders the object with its top-level members in reverse order.
func reverseKeys(t *testing.T, in args) string {
	t.Helper()
	var keys []string
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	slices.Reverse(keys)
	var members []string
	for _, k := range keys {
		v, err := json.Marshal(in[k])
		if err != nil {
			t.Fatal(err)
		}
		members = append(members, fmt.Sprintf("%q:%s", k, v))
	}
	return "{" + strings.Join(members, ",") + "}"
}

func TestMCPErrors(t *testing.T) {
	e := newEnv(t, "")
	s := e.connect(e.agent)
	for _, tc := range []struct {
		changes args
		field   string
	}{
		{args{"project_id": e.otherProject.ID}, "project_id:unavailable"},
		{args{"project_id": e.archivedProject.ID}, "project_id:unavailable"},
		{args{"work_type_id": ids.New()}, "work_type_id:unavailable"},
		{args{"work_date": "2020-02-30"}, "work_date:invalid"},
	} {
		e.fails(s, "register_time", e.timeArgs(tc.changes), "validation_failed", tc.field)
	}
	e.fails(s, "register_mileage", e.mileageArgs(args{"route_id": ids.New()}), "validation_failed", "route_id:unavailable")
	res := e.raw(s, "register_time", e.timeArgs(args{"project_id": e.otherProject.ID}))
	if got := text(res); strings.Contains(got, "Elsewhere") || strings.Contains(got, e.otherProject.ID) {
		t.Error("names another organization's record", got)
	}

	// Fixed messages of the other codes.
	res = e.raw(s, "update_time_entry", args{"id": ids.New(), "version": 1, "description": "x"})
	if got := text(res); got != `{"error":{"code":"not_found","message":"Not found."}}` {
		t.Error(got)
	}

	// An unexpected failure keeps its cause to the log.
	e.exec("DROP TABLE time_entries")
	res = e.raw(s, "register_time", e.timeArgs(args{"idempotency_key": "broken"}))
	if got := text(res); !res.IsError || got != `{"error":{"code":"internal_error","message":"Something went wrong."}}` {
		t.Error(got)
	}
	if !strings.Contains(e.logs.String(), "no such table") {
		t.Error("cause not logged", e.logs)
	}
}

func TestMCPLogs(t *testing.T) {
	e := newEnv(t, "")
	s := e.connect(e.agent)
	secret := "Confidential bakery recipe"
	e.call(s, "register_time", e.timeArgs(args{"description": secret}))
	e.raw(s, "register_time", e.timeArgs(args{"description": secret, "user_id": e.bob}))
	e.raw(s, "register_time", e.timeArgs(args{"description": secret, "project_id": ids.New(), "idempotency_key": "k2"}))
	e.send(request{header: auth1(e.agent), body: `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope","arguments":{"d":"` + secret + `"}}}`})
	e.send(request{header: auth1(e.agent), body: secret})
	e.exec("DROP TABLE time_entries")
	e.raw(s, "register_time", e.timeArgs(args{"description": secret, "idempotency_key": "k3"}))
	logs := e.logs.String()
	for _, hidden := range []string{secret, e.agent, "tkr_"} {
		if strings.Contains(logs, hidden) {
			t.Errorf("logs contain %q: %s", hidden, logs)
		}
	}
}

// TestMCPAcceptance is the roadmap scenario: register billable time and a
// non-billable trip together, find both, and retry safely.
func TestMCPAcceptance(t *testing.T) {
	e := newEnv(t, "")
	s := e.connect(e.agent)
	work := e.workArgs("acceptance")
	first := e.call(s, "register_work", work)
	timeID, tripID := field(first, "time_entry", "id").(string), field(first, "mileage_entry", "id").(string)

	day := args{"date_from": "2020-12-09", "date_to": "2020-12-09"}
	found := e.asJSON(e.call(s, "search_entries", day))
	listed := e.rest("/entries", e.agent)
	for _, got := range []string{found, listed} {
		if !strings.Contains(got, timeID) || !strings.Contains(got, tripID) || !strings.Contains(got, `"count":2,`) &&
			!strings.Contains(got, `"count":2}`) {
			t.Error(got)
		}
		if !strings.Contains(got, `"source":"mcp"`) {
			t.Error("source", got)
		}
	}
	if field(first, "time_entry", "duration_minutes") != float64(150) || field(first, "time_entry", "is_billable") != true ||
		field(first, "mileage_entry", "distance_meters") != float64(64000) || field(first, "mileage_entry", "is_billable") != false {
		t.Errorf("%v", first)
	}

	if retry := e.call(s, "register_work", work); retry["replayed"] != true || field(retry, "time_entry", "id") != timeID {
		t.Errorf("%v", retry)
	}
	if n := e.count("SELECT count(*) FROM time_entries") + e.count("SELECT count(*) FROM mileage_entries"); n != 2 {
		t.Error("duplicates", n)
	}
	changed := e.workArgs("acceptance")
	changed["time"].(args)["duration_minutes"] = 180
	e.fails(s, "register_work", changed, "idempotency_key_reused", "")
	e.fails(s, "search_entries", with(day, args{"user_id": e.bob}), "forbidden", "")
}
