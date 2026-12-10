package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/ids"
)

// billingEnv is the synthetic December 2026 of the billing rules. one, two and
// trip are outstanding, internal is not billable, gone is deleted and foreign
// belongs to the organization "sample".
type billingEnv struct {
	*catalogEnv
	base, aliceID, bobID                    string
	customer, shop, development, meeting    string
	one, two, trip, internal, gone, foreign string
}

func newBillingEnv(t *testing.T) *billingEnv {
	t.Helper()
	e := &billingEnv{catalogEnv: newCatalogEnv(t)}
	e.add("example", "bob")
	e.add("sample", "alice")
	e.base = "/organizations/" + e.orgA
	e.aliceID = decode(t, e.get("/me", e.alice))["id"].(string)
	e.bobID = decode(t, e.get("/me", e.bob))["id"].(string)
	id := func(path, body string) string { return e.create(path, body)["id"].(string) }
	e.customer = id("/customers", `{"name":"Acme Bakery"}`)
	e.shop = id("/projects", `{"name":"Webshop rebuild","customer_id":"`+e.customer+`"}`)
	backend := id("/projects", `{"name":"Administration"}`)
	e.development = id("/work-types", `{"name":"Development"}`)
	e.meeting = id("/work-types", `{"name":"Meetings"}`)

	work := func(user, project, workType, date string, minutes int) string {
		return id("/time-entries", fmt.Sprintf(`{"user_id":%q,"project_id":%q,"work_type_id":%q,"work_date":%q,"duration_minutes":%d,"description":"Work"}`,
			user, project, workType, date, minutes))
	}
	e.one = work(e.aliceID, e.shop, e.development, "2026-12-02", 240)
	e.trip = id("/mileage-entries", fmt.Sprintf(`{"project_id":%q,"work_date":"2026-12-02","distance_meters":64000,"origin":"Office","destination":"Station","purpose":"Visit"}`, e.shop))
	e.two = work(e.bobID, e.shop, e.meeting, "2026-12-04", 210)
	e.internal = work(e.aliceID, backend, e.development, "2026-12-07", 150)
	e.gone = work(e.aliceID, e.shop, e.development, "2026-12-08", 60)
	expectStatus(t, e.send("DELETE", e.base+"/time-entries/"+e.gone+"?version=1", "", e.alice), 200, "")

	sample := "/organizations/" + e.orgB
	other := func(path, body string) string {
		rec := e.send("POST", sample+path, body, e.bob)
		if rec.Code != 201 {
			t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body)
		}
		return decode(t, rec)["id"].(string)
	}
	project := other("/projects", `{"name":"Sample project","customer_id":"`+other("/customers", `{"name":"Sample Customer"}`)+`"}`)
	e.foreign = other("/time-entries", fmt.Sprintf(`{"user_id":%q,"project_id":%q,"work_type_id":%q,"work_date":"2026-12-02","duration_minutes":120,"description":"Work"}`,
		e.aliceID, project, other("/work-types", `{"name":"Development"}`)))
	return e
}

func item(kind, id string, version int) string {
	return fmt.Sprintf(`{"kind":%q,"id":%q,"version":%d}`, kind, id, version)
}

func batch(items ...string) string { return `{"items":[` + strings.Join(items, ",") + `]}` }

// post sends a process or reopen request of alice.
func (e *billingEnv) post(action, body, key string) *httptest.ResponseRecorder {
	header := map[string]string{}
	if key != "" {
		header["Idempotency-Key"] = key
	}
	return e.do(req{method: "POST", path: e.base + "/billing/" + action, body: body, cookie: e.alice, header: header})
}

func (e *billingEnv) read(path string) string {
	e.t.Helper()
	rec := e.get(e.base+path, e.alice)
	if rec.Code != 200 {
		e.t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
	}
	return strings.TrimSpace(rec.Body.String())
}

func (e *billingEnv) count(query string) int {
	e.t.Helper()
	var n int
	e.must(e.db.SQL().QueryRow(query).Scan(&n))
	return n
}

func (e *billingEnv) three(version int) []string {
	return []string{item("time", e.one, version), item("mileage", e.trip, version), item("time", e.two, version)}
}

func contains(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(got, w) {
			t.Errorf("%s\nlacks %s", got, w)
		}
	}
}

func TestBillingWorkedExample(t *testing.T) {
	e := newBillingEnv(t)
	want := `{"state":"unprocessed","mileage_excluded":false,` +
		`"totals":{"count":3,"time_count":2,"time_minutes":450,"mileage_count":1,"mileage_meters":64000},` +
		`"groups":[{"customer":{"id":"` + e.customer + `","name":"Acme Bakery","archived":false},"project":{"id":"` + e.shop +
		`","name":"Webshop rebuild","archived":false},"time_count":2,"time_minutes":450,"mileage_count":1,"mileage_meters":64000}]}`
	if got := e.read("/billing"); got != want {
		t.Fatalf("%s\nwant %s", got, want)
	}
	contains(t, e.read("/billing?work_type_id="+e.development), `"mileage_excluded":true`,
		`"totals":{"count":1,"time_count":1,"time_minutes":240,"mileage_count":0,"mileage_meters":0}`)
	wantSelection := `{"count":3,"limit":1000,"too_large":false,"items":[` + strings.Join(e.three(1), ",") + `]}`
	if got := e.read("/billing/selection"); got != wantSelection {
		t.Fatalf("%s\nwant %s", got, wantSelection)
	}

	body := batch(e.three(1)...)
	first := e.post("process", body, "k1")
	if first.Code != 200 || first.Header().Get("Idempotency-Replayed") != "" || first.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s", first.Code, first.Body)
	}
	contains(t, first.Body.String(), `{"count":3,"time_minutes":450,"mileage_meters":64000,"processed_at":"`, `"items":[`+strings.Join(e.three(2), ",")+`]}`)
	for _, path := range []string{"/entries/time/" + e.one, "/entries/mileage/" + e.trip, "/entries/time/" + e.two} {
		contains(t, e.read(path+"/history"), `"action":"processed"`, `"changes":{"processed_at":"`)
	}
	audits := e.count("SELECT count(*) FROM audit_events")
	again := e.post("process", body, "k1")
	if again.Code != 200 || again.Header().Get("Idempotency-Replayed") != "true" || again.Body.String() != first.Body.String() {
		t.Fatalf("%d %v %s", again.Code, again.Header(), again.Body)
	}
	if e.count("SELECT count(*) FROM audit_events") != audits {
		t.Fatal("a replay was audited")
	}

	rec := e.post("process", batch(item("time", e.one, 2), item("time", e.internal, 1)), "k2")
	wantStale := `{"error":{"code":"selection_stale","message":"Some entries changed or cannot be processed. Reload the selection.","items":[` +
		`{"kind":"time","id":"` + e.one + `","reason":"already_processed"},{"kind":"time","id":"` + e.internal + `","reason":"not_billable"}]}}`
	if rec.Code != 409 || strings.TrimSpace(rec.Body.String()) != wantStale || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s\nwant %s", rec.Code, rec.Body, wantStale)
	}
	rec = e.post("process", batch(item("time", e.foreign, 1)), "k3")
	expectStatus(t, rec, 409, "selection_stale")
	contains(t, rec.Body.String(), `{"kind":"time","id":"`+e.foreign+`","reason":"not_found"}`)
	expectStatus(t, e.post("process", batch(item("time", e.one, 2)), "k1"), 409, "idempotency_key_reused")

	path := e.base + "/time-entries/" + e.one
	expectStatus(t, e.send("PATCH", path, `{"version":2,"description":"Checkout flow"}`, e.alice), 409, "entry_processed")
	reopened := e.post("reopen", batch(item("time", e.one, 2)), "k1")
	if reopened.Code != 200 || strings.Contains(reopened.Body.String(), "processed_at") {
		t.Fatalf("%d %s", reopened.Code, reopened.Body)
	}
	contains(t, reopened.Body.String(), `{"count":1,"time_minutes":240,"mileage_meters":0,"items":[`+item("time", e.one, 3)+`]}`)
	contains(t, e.read("/entries/time/"+e.one+"/history"), `"action":"reopened"`, `"processed_by":"`+e.aliceID+`"`)
	expectStatus(t, e.send("PATCH", path, `{"version":3,"description":"Checkout flow"}`, e.alice), 200, "")
	contains(t, e.read("/billing?state=processed"), `"state":"processed"`, `"totals":{"count":2,`)

	// A replay returns the original answer, even after a reopen.
	if late := e.post("process", body, "k1"); late.Code != 200 || late.Body.String() != first.Body.String() {
		t.Fatalf("%d %s", late.Code, late.Body)
	}
	for _, p := range []string{"/billing?state=billable", "/billing/selection?state=billable"} {
		if got := e.read(p); strings.Contains(got, e.foreign) || strings.Contains(got, "Sample") || strings.Contains(got, e.gone) {
			t.Fatal(got)
		}
	}
}

func TestBillingFilters(t *testing.T) {
	e := newBillingEnv(t)
	for _, path := range []string{"/billing", "/billing/selection"} {
		for _, q := range []string{"state=non_billable", "state=open", "state=", "kind=week", "date_from=x",
			"date_from=2026-12-02&date_to=2026-12-01", "user_id=x", "customer_id=x", "project_id=none", "work_type_id=x", "q=" + strings.Repeat("a", 101)} {
			expectStatus(t, e.get(e.base+path+"?"+q, e.alice), 400, "invalid_request")
		}
		expectStatus(t, e.get("/organizations/"+e.orgB+path+"?user_id="+e.bobID, e.bob), 200, "")
	}
	// Every filter of the list narrows billing alike.
	for query, count := range map[string]int{
		"kind=time": 2, "kind=mileage": 1, "date_from=2026-12-03": 1, "date_to=2026-12-02": 2, "user_id=" + e.bobID: 1,
		"customer_id=" + e.customer: 3, "customer_id=none": 0, "project_id=" + e.shop: 3, "work_type_id=" + e.meeting: 1,
		"q=station": 1, "state=billable": 3, "state=unprocessed": 3, "state=processed": 0,
	} {
		contains(t, e.read("/billing/selection?"+query), fmt.Sprintf(`{"count":%d,`, count))
		contains(t, e.read("/billing?"+query), fmt.Sprintf(`"totals":{"count":%d,`, count))
		list := e.read("/entries?" + query)
		if !strings.Contains(query, "state=") {
			list = e.read("/entries?state=unprocessed&" + query)
		}
		contains(t, list, fmt.Sprintf(`"totals":{"count":%d,`, count))
	}
	contains(t, e.read("/entries?state=billable"), `"totals":{"count":3,"time_minutes":450,"mileage_meters":64000}`)
	if rec := e.get(e.base+"/exports/entries.csv?state=billable", e.alice); rec.Code != 200 || strings.Count(rec.Body.String(), "\r\n") != 4 {
		t.Fatalf("%d %q", rec.Code, rec.Body)
	}
}

func TestBillingProcessGuards(t *testing.T) {
	e := newBillingEnv(t)
	good := batch(item("time", e.one, 1))
	for _, action := range []string{"process", "reopen"} {
		path := e.base + "/billing/" + action
		rec := e.post(action, good, "")
		expectStatus(t, rec, 400, "idempotency_key_required")
		contains(t, rec.Body.String(), "Idempotency-Key is required for this request.")
		expectStatus(t, e.post(action, good, "has space"), 400, "invalid_request")
		// The body is read before the key, and the key before the items.
		expectStatus(t, e.post(action, `{`, ""), 400, "invalid_request")
		expectStatus(t, e.post(action, `{"items":[],"all":true}`, ""), 400, "invalid_request")
		expectStatus(t, e.post(action, `{"items":[]}`, ""), 400, "idempotency_key_required")
		expectStatus(t, e.do(req{method: "POST", path: path, body: good, cookie: e.alice,
			header: map[string]string{"Idempotency-Key": "k", "Origin": "https://evil.example.org", "Sec-Fetch-Site": "cross-site"}}), 403, "cross_origin")
		expectStatus(t, e.do(req{method: "POST", path: path, body: good, header: map[string]string{"Idempotency-Key": "k"}}), 401, "unauthenticated")
	}
	expectStatus(t, e.post("process", good, "same"), 200, "")
	expectStatus(t, e.post("process", batch(item("time", e.two, 1)), "same"), 409, "idempotency_key_reused")
	expectStatus(t, e.post("process", " "+good, "same"), 409, "idempotency_key_reused")
	// The key is scoped to the operation.
	expectStatus(t, e.post("reopen", batch(item("time", e.one, 2)), "same"), 200, "")

	_, err := e.admin.SetArchived(context.Background(), "example", true)
	e.must(err)
	// The archived organization comes before the body, also for a replay.
	for _, body := range []string{good, `{`} {
		expectStatus(t, e.post("process", body, "same"), 409, "organization_archived")
		expectStatus(t, e.post("reopen", body, ""), 409, "organization_archived")
	}
	contains(t, e.read("/billing"), `"totals":{"count":3,`)
}

func TestBillingBodyLimit(t *testing.T) {
	e := newBillingEnv(t)
	items := make([]string, 1000)
	for i := range items {
		id := ids.New()
		items[i] = item("mileage", id, 1)
		_, err := e.db.SQL().Exec(`INSERT INTO mileage_entries (id, organization_id, user_id, project_id, work_date, distance_meters, origin,
		        destination, return_trip, purpose, search_key, is_billable, created_at, created_by, created_source, updated_at, updated_by, updated_source)
		    VALUES (?, ?, ?, ?, '2026-11-01', 1000, 'Office', 'Station', 0, 'Visit', '', 1,
		        '2026-11-01T00:00:00.000Z', ?, 'ui', '2026-11-01T00:00:00.000Z', ?, 'ui')`, id, e.orgA, e.aliceID, e.shop, e.aliceID, e.aliceID)
		e.must(err)
	}
	body := batch(items...)
	if len(body) <= maxBodyBytes || len(body) > maxBillingBodyBytes {
		t.Fatalf("body of %d bytes", len(body))
	}
	large := body + strings.Repeat(" ", 129<<10-len(body))
	for _, action := range []string{"process", "reopen"} {
		expectStatus(t, e.post(action, large, "big"), http.StatusRequestEntityTooLarge, "request_too_large")
	}
	rec := e.post("process", body, "batch")
	expectStatus(t, rec, 200, "")
	contains(t, rec.Body.String(), `{"count":1000,"time_minutes":0,"mileage_meters":1000000,`)
	// Every other route keeps 64 KiB.
	expectStatus(t, e.send("POST", e.base+"/time-entries", body, e.alice), http.StatusRequestEntityTooLarge, "request_too_large")
	expectStatus(t, e.send("PATCH", e.base+"/time-entries/"+e.one, body, e.alice), http.StatusRequestEntityTooLarge, "request_too_large")
}

func TestBillingValidation(t *testing.T) {
	e := newBillingEnv(t)
	valid := item("time", e.one, 1)
	many := make([]string, 1001)
	for i := range many {
		many[i] = item("week", "x", 0)
	}
	field := func(name, code string) FieldError { return FieldError{Field: name, Code: code} }
	for name, tc := range map[string]struct {
		body string
		want []FieldError
	}{
		"missing":  {`{}`, []FieldError{field("items", "required")}},
		"null":     {`{"items":null}`, []FieldError{field("items", "required")}},
		"empty":    {`{"items":[]}`, []FieldError{field("items", "required")}},
		"too many": {batch(many...), []FieldError{field("items", "too_many")}},
		"repeated": {batch(valid, item("time", e.two, 1), item("time", e.one, 2), valid), []FieldError{field("items", "duplicate")}},
		"every field, in order, before duplicates": {batch(valid, valid, item("week", "x", 0), `{"kind":"time","id":"`+e.two+`"}`), []FieldError{
			field("items[2].kind", "invalid"), field("items[2].id", "invalid"), field("items[2].version", "invalid"), field("items[3].version", "invalid"),
		}},
		"negative version": {batch(item("mileage", e.trip, -1)), []FieldError{field("items[0].version", "invalid")}},
	} {
		for _, action := range []string{"process", "reopen"} {
			rec := e.post(action, tc.body, "v")
			expectStatus(t, rec, 422, "validation_failed")
			var got struct{ Error struct{ Fields []FieldError } }
			e.must(json.Unmarshal(rec.Body.Bytes(), &got))
			if fmt.Sprint(got.Error.Fields) != fmt.Sprint(tc.want) {
				t.Errorf("%s %s: %v, want %v", action, name, got.Error.Fields, tc.want)
			}
		}
	}
	// The same ID under both kinds is not a repeat.
	expectStatus(t, e.post("process", batch(valid, item("mileage", e.one, 1)), "v"), 409, "selection_stale")
	expectStatus(t, e.post("process", `{"items":[{"kind":"time","id":"`+e.one+`","version":1,"extra":1}]}`, "v"), 400, "invalid_request")
}

func TestProcessedLock(t *testing.T) {
	e := newBillingEnv(t)
	expectStatus(t, e.post("process", batch(e.three(1)...), "k"), 200, "")
	entry, trip := e.base+"/time-entries/"+e.one, e.base+"/mileage-entries/"+e.trip
	for _, r := range []struct{ method, path, body string }{
		{"PATCH", entry, `{"version":2,"description":"x"}`},
		{"PATCH", entry, `{"version":2,"billable_override":false}`},
		{"DELETE", entry + "?version=2", ""},
		{"POST", entry + "/restore", `{"version":2}`},
		{"PATCH", trip, `{"version":2,"purpose":"x"}`},
		{"PATCH", trip, `{"version":2,"billable_override":false}`},
		{"DELETE", trip + "?version=2", ""},
		{"POST", trip + "/restore", `{"version":2}`},
	} {
		expectStatus(t, e.send(r.method, r.path, r.body, e.alice), 409, "entry_processed")
	}
	expectStatus(t, e.post("reopen", batch(item("time", e.one, 2), item("mileage", e.trip, 2)), "k"), 200, "")
	expectStatus(t, e.send("PATCH", entry, `{"version":3,"billable_override":false}`, e.alice), 200, "")
	expectStatus(t, e.send("PATCH", trip, `{"version":3,"purpose":"x"}`, e.alice), 200, "")

	// A non-billable entry is never processed and still counts in the list.
	rec := e.post("process", batch(item("time", e.internal, 1)), "n")
	expectStatus(t, rec, 409, "selection_stale")
	contains(t, rec.Body.String(), `"reason":"not_billable"`)
	contains(t, e.read("/entries"), `"totals":{"count":4,"time_minutes":600,"mileage_meters":64000}`)
}

func TestHistoryProcessedReopened(t *testing.T) {
	e := newBillingEnv(t)
	expectStatus(t, e.post("process", batch(item("mileage", e.trip, 1)), "k"), 200, "")
	expectStatus(t, e.post("reopen", batch(item("mileage", e.trip, 2)), "k"), 200, "")
	var got struct {
		Items []struct {
			Action  string
			Source  string
			Changes map[string]string
		}
	}
	rec := e.get(e.base+"/entries/mileage/"+e.trip+"/history", e.alice)
	// The creation has other change values, so only the last two are decoded.
	var raw struct{ Items []json.RawMessage }
	e.must(json.Unmarshal(rec.Body.Bytes(), &raw))
	if len(raw.Items) != 3 {
		t.Fatal(rec.Body)
	}
	e.must(json.Unmarshal([]byte(`{"items":[`+string(raw.Items[1])+`,`+string(raw.Items[2])+`]}`), &got))
	processed, reopened := got.Items[0], got.Items[1]
	if processed.Action != "processed" || reopened.Action != "reopened" || processed.Source != "ui" || len(processed.Changes) != 1 ||
		len(reopened.Changes) != 2 || reopened.Changes["processed_at"] != processed.Changes["processed_at"] || reopened.Changes["processed_by"] != e.aliceID {
		t.Fatal(rec.Body)
	}
}

func TestBillingTokens(t *testing.T) {
	e := newBillingEnv(t)
	token := func(preset string) string {
		return e.create("/api-tokens", `{"label":"`+preset+`","preset":"`+preset+`","expires_in_days":90}`)["secret"].(string)
	}
	agent, reports := token("agent"), token("agent-reports")
	path := e.base + "/billing"

	rec := e.bearer("GET", path+"?state=billable", "", agent)
	expectStatus(t, rec, 200, "")
	contains(t, rec.Body.String(), `"totals":{"count":2,"time_count":1,"time_minutes":240,"mileage_count":1,"mileage_meters":64000}`)
	expectStatus(t, e.bearer("GET", path+"?user_id="+e.bobID, "", agent), 403, "forbidden")
	contains(t, e.bearer("GET", path, "", reports).Body.String(), `"totals":{"count":3,`)
	for _, secret := range []string{agent, reports} {
		expectStatus(t, e.bearer("GET", path+"/selection", "", secret), 403, "forbidden")
		for _, action := range []string{"process", "reopen"} {
			expectStatus(t, e.bearer("POST", path+"/"+action, batch(item("time", e.one, 1)), secret, "Idempotency-Key", "t"), 403, "forbidden")
		}
	}
	if n := e.count("SELECT count(*) FROM time_entries WHERE processed_at IS NOT NULL"); n != 0 {
		t.Fatal(n)
	}
}
