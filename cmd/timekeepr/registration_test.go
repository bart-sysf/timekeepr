package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/api"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/config"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/logging"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/server"
)

// TestRegistrationAcceptance runs the M3 registration scenarios of the roadmap
// over HTTP.
func TestRegistrationAcceptance(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(nil)
	origin := "http://" + ts.Listener.Addr().String()
	cfg, err := config.Load([]string{"TIMEKEEPR_DATA_DIR=" + dir, "TIMEKEEPR_EXTERNAL_ORIGIN=" + origin})
	if err != nil {
		t.Fatal(err)
	}
	log, err := logging.New(io.Discard, "error", "text")
	if err != nil {
		t.Fatal(err)
	}
	srv := server.New(server.Deps{Version: "test", DB: db, Logger: log, API: api.Deps{
		Auth: auth.NewService(db, cfg.SessionMaxAge, cfg.SessionIdleTimeout), Orgs: &organization.Service{DB: db},
		Catalog: &catalog.Service{DB: db}, Entries: &entries.Service{DB: db}, ExternalOrigin: cfg.ExternalOrigin,
	}})
	ts.Config.Handler = srv.Handler()
	ts.Start()
	t.Cleanup(func() { ts.Close(); _ = db.Close() })

	mustCLI(t, dir, "", "org", "create", "--name", "Example", "--slug", "example", "--timezone", "Europe/Amsterdam")
	mustCLI(t, dir, "", "org", "create", "--name", "Sample Studio", "--slug", "sample", "--timezone", "Europe/Amsterdam")
	for _, u := range []string{"alice", "bob"} {
		mustCLI(t, dir, pw, "user", "create", "--username", u, "--display-name", strings.ToUpper(u[:1])+u[1:]+" Example", "--password-stdin")
	}
	mustCLI(t, dir, "", "org", "add-user", "example", "alice")
	mustCLI(t, dir, "", "org", "add-user", "sample", "bob")

	call := func(method, path, body, cookie string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+"/api/v1"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		req.Header.Set("Origin", origin)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "timekeepr_session", Value: cookie})
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	login := func(user string) string {
		t.Helper()
		resp, err := http.Post(ts.URL+"/api/v1/auth/login", "application/json", strings.NewReader(`{"username":"`+user+`","password":"`+pw+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		for _, c := range resp.Cookies() {
			if c.Name == "timekeepr_session" {
				return c.Value
			}
		}
		t.Fatal("no cookie for " + user)
		return ""
	}
	alice, bob := login("alice"), login("bob")
	orgID := func(token string) string {
		t.Helper()
		_, body := call("GET", "/organizations", "", token)
		var l struct{ Items []struct{ ID string } }
		if err := json.Unmarshal([]byte(body), &l); err != nil || len(l.Items) != 1 {
			t.Fatal(body)
		}
		return l.Items[0].ID
	}
	base, other := "/organizations/"+orgID(alice), "/organizations/"+orgID(bob)

	type object = map[string]any
	// ask sends a request as alice and decodes the expected answer.
	ask := func(method, path, body string, status int) object {
		t.Helper()
		code, raw := call(method, base+path, body, alice)
		if code != status {
			t.Fatalf("%s %s %s: %d %s", method, path, body, code, raw)
		}
		var m object
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(raw)
		}
		return m
	}
	create := func(path, body string) object { t.Helper(); return ask("POST", path, body, 201) }
	id := func(m object) string { return m["id"].(string) }

	// The catalog, through the M2 API.
	customer := create("/customers", `{"name":"Example Customer"}`)
	web := create("/projects", fmt.Sprintf(`{"name":"Website maintenance","customer_id":%q}`, id(customer)))
	internal := create("/projects", `{"name":"Internal administration"}`)
	dev := create("/work-types", `{"name":"Development"}`)
	meetings := create("/work-types", `{"name":"Meetings"}`)
	route := create("/routes", fmt.Sprintf(`{"name":"Office – Example Customer","origin":"Office","destination":"Example Customer site","distance_meters":32500,"default_project_id":%q}`, id(web)))

	timeBody := func(project, workType object, rest string) string {
		return fmt.Sprintf(`{"project_id":%q,"work_type_id":%q,%s}`, id(project), id(workType), rest)
	}
	byDuration := create("/time-entries", timeBody(web, dev, `"work_date":"2027-01-15","duration_minutes":150,"description":"Maintenance of deployment pipelines"`))
	byClock := create("/time-entries", timeBody(web, dev, `"work_date":"2027-01-15","start_time":"09:00","end_time":"11:30","description":"Release review"`))
	if byDuration["duration_minutes"].(float64) != 150 || byClock["duration_minutes"].(float64) != 150 {
		t.Fatalf("%v %v", byDuration, byClock)
	}
	skipped := ask("POST", "/time-entries", timeBody(web, dev, `"work_date":"2027-03-28","start_time":"02:30","end_time":"04:00","description":"Night"`), 422)
	if got := fmt.Sprint(skipped["error"].(object)["fields"]); got != "[map[code:nonexistent field:start_time]]" {
		t.Fatal(got)
	}

	// Mileage alone and with time; an invalid purpose creates neither.
	alone := create("/mileage-entries", fmt.Sprintf(`{"route_id":%q,"work_date":"2027-01-15","purpose":"Deployment workshop"}`, id(route)))
	if alone["distance_meters"].(float64) != 32500 {
		t.Fatalf("%v", alone)
	}
	combined := func(purpose string) string {
		return `{"time":` + timeBody(web, meetings, `"work_date":"2027-01-16","duration_minutes":60,"description":"Workshop"`) +
			fmt.Sprintf(`,"mileage":{"route_id":%q,"work_date":"2027-01-16","return_trip":true,"purpose":%q}}`, id(route), purpose)
	}
	both := create("/registrations", combined("Customer visit"))
	if both["mileage_entry"].(object)["distance_meters"].(float64) != 65000 {
		t.Fatalf("%v", both)
	}
	totals := func() string { return fmt.Sprint(ask("GET", "/entries", "", 200)["totals"]) }
	before := totals()
	ask("POST", "/registrations", combined(""), 422)
	if after := totals(); after != before || before != "map[count:5 mileage_meters:97500 time_minutes:360]" {
		t.Fatalf("%s then %s", before, after)
	}

	// Overrides win over both defaults and survive rule changes.
	no := create("/time-entries", timeBody(web, dev, `"work_date":"2027-01-17","duration_minutes":30,"description":"Warranty fix","billable_override":false`))
	yes := create("/time-entries", timeBody(internal, dev, `"work_date":"2027-01-17","duration_minutes":30,"description":"Rechargeable admin","billable_override":true`))
	ask("PATCH", "/projects/"+id(web), `{"version":1,"time_billable_default":false,"mileage_billable_default":false}`, 200)
	ask("PUT", "/projects/"+id(internal)+"/work-type-rules/"+id(dev), `{"version":1,"billable":false}`, 200)
	for entry, want := range map[string]bool{id(no): false, id(yes): true, id(byDuration): true} {
		if got := ask("GET", "/time-entries/"+entry, "", 200); got["is_billable"] != want {
			t.Fatalf("%v, want %v", got, want)
		}
	}

	// Two edits of one version: one wins, one conflicts.
	results := make(chan int, 2)
	for _, text := range []string{"First edit", "Second edit"} {
		go func() {
			code, _ := call("PATCH", base+"/time-entries/"+id(byClock), `{"version":1,"description":"`+text+`"}`, alice)
			results <- code
		}()
	}
	if a, b := <-results, <-results; a+b != 200+409 {
		t.Fatalf("%d and %d", a, b)
	}

	// Search by description, route text and project name.
	for query, want := range map[string]float64{"pipelines": 1, "customer+site": 2, "internal+admin": 1} {
		got := ask("GET", "/entries?q="+query, "", 200)["totals"].(object)["count"]
		if got != want {
			t.Errorf("%s: %v, want %v", query, got, want)
		}
	}

	// The export matches the stored values.
	code, raw := call("GET", base+"/exports/entries.csv", "", alice)
	if code != 200 {
		t.Fatalf("%d %s", code, raw)
	}
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(raw, "\ufeff"))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	items := ask("GET", "/entries?sort=date_asc", "", 200)["items"].([]any)
	if len(records) != len(items)+1 || len(items) != 7 {
		t.Fatalf("%d rows for %d entries", len(records)-1, len(items))
	}
	name := func(v any) string {
		if v == nil {
			return ""
		}
		m := v.(object)
		if n, ok := m["name"]; ok {
			return n.(string)
		}
		return m["display_name"].(string)
	}
	text := func(v any) string {
		switch n := v.(type) {
		case nil:
			return ""
		case float64:
			return fmt.Sprintf("%.0f", n)
		}
		return fmt.Sprint(v)
	}
	for i, item := range items {
		e := item.(object)
		description, km := e["description"], ""
		if e["kind"] == "mileage" {
			description = e["purpose"]
			km = map[float64]string{32500: "32.5", 65000: "65"}[e["distance_meters"].(float64)]
		}
		want := []string{text(e["kind"]), id(e), text(e["work_date"]), name(e["user"]), name(e["customer"]), name(e["project"]), name(e["work_type"]),
			text(e["duration_minutes"]), text(e["distance_meters"]), km, text(e["origin"]), text(e["destination"]), text(e["return_trip"]),
			text(description), text(e["is_billable"]), text(e["billable_override"]), text(e["state"]), text(e["processed_at"]),
			text(e["created_at"]), text(e["updated_at"]), text(e["source"])}
		if strings.Join(records[i+1], "|") != strings.Join(want, "|") {
			t.Errorf("row %d:\n got %q\nwant %q", i, records[i+1], want)
		}
	}

	// A member of the other organization sees none of the entries.
	for _, item := range items {
		e := item.(object)
		path := "/" + e["kind"].(string) + "-entries/" + id(e)
		for _, p := range []string{base + path, other + path, other + "/entries/" + e["kind"].(string) + "/" + id(e) + "/history"} {
			if code, _ := call("GET", p, "", bob); code != 404 {
				t.Errorf("bob reads %s: %d", p, code)
			}
		}
	}
}
