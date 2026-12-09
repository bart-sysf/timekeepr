package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type entryEnv struct {
	*catalogEnv
	base, project, workType, timeBody, mileageBody string
}

func newEntryEnv(t *testing.T) *entryEnv {
	t.Helper()
	c := newCatalogEnv(t)
	cust := c.create("/customers", `{"name":"Example Customer"}`)
	proj := c.create("/projects", fmt.Sprintf(`{"name":"Website maintenance","customer_id":%q}`, cust["id"]))
	wt := c.create("/work-types", `{"name":"Development"}`)
	e := &entryEnv{catalogEnv: c, base: "/organizations/" + c.orgA, project: proj["id"].(string), workType: wt["id"].(string)}
	e.timeBody = fmt.Sprintf(`{"project_id":%q,"work_type_id":%q,"work_date":"2027-01-15","duration_minutes":60,"description":"Work"}`, e.project, e.workType)
	e.mileageBody = fmt.Sprintf(`{"project_id":%q,"work_date":"2027-01-15","distance_meters":1000,"origin":"Office","destination":"Station","purpose":"Visit"}`, e.project)
	return e
}

func (e *entryEnv) keyed(path, body, key, token string) *httptest.ResponseRecorder {
	return e.do(req{method: "POST", path: path, body: body, cookie: token, header: map[string]string{"Idempotency-Key": key}})
}

func (e *entryEnv) rows(table string) int {
	e.t.Helper()
	var n int
	e.must(e.db.SQL().QueryRow("SELECT count(*) FROM " + table).Scan(&n))
	return n
}

func TestEntryRoutesAreIsolatedPerOrganization(t *testing.T) {
	e := newEntryEnv(t)
	entry := e.create("/time-entries", e.timeBody)["id"].(string)
	mile := e.create("/mileage-entries", e.mileageBody)["id"].(string)
	other := "/organizations/" + e.orgB

	byID := []struct{ method, path, body string }{
		{"GET", "/time-entries/" + entry, ""},
		{"PATCH", "/time-entries/" + entry, `{"version":1,"description":"x"}`},
		{"DELETE", "/time-entries/" + entry + "?version=1", ""},
		{"POST", "/time-entries/" + entry + "/restore", `{"version":1}`},
		{"GET", "/mileage-entries/" + mile, ""},
		{"PATCH", "/mileage-entries/" + mile, `{"version":1,"purpose":"x"}`},
		{"DELETE", "/mileage-entries/" + mile + "?version=1", ""},
		{"POST", "/mileage-entries/" + mile + "/restore", `{"version":1}`},
		{"GET", "/entries/time/" + entry + "/history", ""},
		{"GET", "/entries/mileage/" + mile + "/history", ""},
	}
	// Through one's own organization the ID does not exist; through the other
	// organization the non-member sees nothing.
	for _, r := range byID {
		expectStatus(t, e.send(r.method, other+r.path, r.body, e.bob), 404, "not_found")
		expectStatus(t, e.send(r.method, e.base+r.path, r.body, e.bob), 404, "not_found")
	}
	for _, r := range []struct{ method, path, body string }{
		{"GET", "/entries", ""}, {"GET", "/exports/entries.csv", ""}, {"POST", "/time-entries", e.timeBody},
		{"POST", "/mileage-entries", e.mileageBody}, {"POST", "/registrations", `{}`},
	} {
		expectStatus(t, e.send(r.method, e.base+r.path, r.body, e.bob), 404, "not_found")
	}
	if rec := e.send("GET", other+"/entries", "", e.bob); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"items":[],"next_offset":null,"totals":{"count":0,"time_minutes":0,"mileage_meters":0}`) {
		t.Fatal(rec.Body)
	}
	expectStatus(t, e.send("GET", e.base+"/entries/week/"+entry+"/history", "", e.alice), 404, "not_found")
}

func TestEntryRequestRules(t *testing.T) {
	e := newEntryEnv(t)
	entry := e.create("/time-entries", e.timeBody)
	path := e.base + "/time-entries/" + entry["id"].(string)
	field := func(rec *httptest.ResponseRecorder, field, code string) {
		t.Helper()
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), `"fields":[{"field":"`+field+`","code":"`+code+`"}]`) {
			t.Fatalf("%d %s, want %s %s", rec.Code, rec.Body, field, code)
		}
	}
	// The version comes before the lookup of the entry.
	missing := e.base + "/time-entries/0193b6a2-7c1e-7d3a-9f00-2b6d8e4a1c55"
	field(e.send("PATCH", missing, `{}`, e.alice), "version", "required")
	field(e.send("DELETE", missing, "", e.alice), "version", "required")
	field(e.send("POST", missing+"/restore", `{}`, e.alice), "version", "required")
	expectStatus(t, e.send("PATCH", missing, `{"version":1}`, e.alice), 404, "not_found")
	expectStatus(t, e.send("DELETE", path+"?version=x", "", e.alice), 400, "invalid_request")
	expectStatus(t, e.send("PATCH", path, `{"version":1,"color":"red"}`, e.alice), 400, "invalid_request")
	mile := e.create("/mileage-entries", e.mileageBody)
	expectStatus(t, e.send("PATCH", e.base+"/mileage-entries/"+mile["id"].(string), `{"version":1,"route_id":null}`, e.alice), 400, "invalid_request")
	field(e.send("PATCH", path, `{"version":1,"description":null}`, e.alice), "description", "invalid")

	// Two writes with one version: one wins.
	expectStatus(t, e.send("PATCH", path, `{"version":1,"description":"First"}`, e.alice), 200, "")
	rec := e.send("PATCH", path, `{"version":1,"description":"Second"}`, e.alice)
	expectStatus(t, rec, 409, "version_conflict")

	rec = e.send("DELETE", path+"?version=2", "", e.alice)
	if m := decode(t, rec); rec.Code != 200 || m["deleted"] != true || m["version"].(float64) != 3 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	expectStatus(t, e.send("GET", path, "", e.alice), 404, "not_found")
	expectStatus(t, e.send("DELETE", path+"?version=3", "", e.alice), 200, "")
	if rec := e.send("GET", e.base+"/entries/time/"+entry["id"].(string)+"/history", "", e.alice); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"action":"deleted"`) {
		t.Fatal(rec.Body)
	}
	rec = e.send("POST", path+"/restore", `{"version":3}`, e.alice)
	if m := decode(t, rec); rec.Code != 200 || m["deleted"] != false || m["version"].(float64) != 4 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	e.must(e.exec("UPDATE time_entries SET processed_at = '2027-01-20T00:00:00.000Z', processed_by = created_by"))
	rec = e.send("PATCH", path, `{"version":4,"description":"x"}`, e.alice)
	expectStatus(t, rec, 409, "entry_processed")
	if !strings.Contains(rec.Body.String(), "This entry is processed. Reopen it first.") {
		t.Fatal(rec.Body)
	}

	rec = e.send("POST", e.base+"/registrations", `{"time":`+e.timeBody+`,"mileage":{"work_date":"2027-01-15","project_id":"`+e.project+`","distance_meters":1,"origin":"A","destination":"B","purpose":""}}`, e.alice)
	field(rec, "mileage.purpose", "required")
	field(e.send("POST", e.base+"/registrations", `{}`, e.alice), "time", "required")

	// The project now has entries, so its customer is fixed.
	rec = e.send("PATCH", e.base+"/projects/"+e.project, `{"version":1,"customer_id":null}`, e.alice)
	expectStatus(t, rec, 409, "project_has_entries")
	if !strings.Contains(rec.Body.String(), "This project has entries. Create a new project instead.") {
		t.Fatal(rec.Body)
	}
}

func (e *entryEnv) exec(query string) error {
	_, err := e.db.SQL().Exec(query)
	return err
}

func TestEntryListAndExportParameters(t *testing.T) {
	e := newEntryEnv(t)
	e.create("/time-entries", e.timeBody)
	e.create("/mileage-entries", e.mileageBody)
	for _, q := range []string{
		"kind=week", "kind=", "date_from=2027-1-1", "date_to=x", "date_from=2027-02-01&date_to=2027-01-01", "user_id=x", "customer_id=x",
		"project_id=none", "work_type_id=x", "state=open", "q=" + strings.Repeat("a", 101), "sort=name", "limit=0", "limit=201", "limit=x", "offset=-1",
	} {
		expectStatus(t, e.send("GET", e.base+"/entries?"+q, "", e.alice), 400, "invalid_request")
	}
	for _, q := range []string{"limit=1", "offset=0", "sort=date_asc", "kind=week"} {
		expectStatus(t, e.send("GET", e.base+"/exports/entries.csv?"+q, "", e.alice), 400, "invalid_request")
	}
	rec := e.send("GET", e.base+"/entries?limit=1&sort=date_asc&q=&date_from=2027-01-15&date_to=2027-01-15", "", e.alice)
	if m := decode(t, rec); rec.Code != 200 || len(m["items"].([]any)) != 1 || m["next_offset"].(float64) != 1 || m["totals"].(map[string]any)["count"].(float64) != 2 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = e.send("GET", e.base+"/exports/entries.csv?kind=time", "", e.alice)
	// The test clock is 2026-03-01; the entry service uses the real one.
	disposition := rec.Header().Get("Content-Disposition")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" || rec.Header().Get("Cache-Control") != "no-store" ||
		!strings.HasPrefix(disposition, `attachment; filename="timekeepr-entries-example-2`) || !strings.HasSuffix(disposition, `.csv"`) ||
		strings.Count(rec.Body.String(), "\r\n") != 2 {
		t.Fatalf("%d %v %q", rec.Code, rec.Header(), rec.Body)
	}
}

func TestIdempotentCreates(t *testing.T) {
	e := newEntryEnv(t)
	reg := `{"time":` + e.timeBody + `,"mileage":` + e.mileageBody + `}`
	for _, tc := range []struct{ path, body string }{
		{e.base + "/time-entries", e.timeBody}, {e.base + "/mileage-entries", e.mileageBody}, {e.base + "/registrations", reg},
	} {
		first := e.keyed(tc.path, tc.body, "key-1", e.alice)
		if first.Code != 201 || first.Header().Get("Idempotency-Replayed") != "" {
			t.Fatalf("%s: %d %s", tc.path, first.Code, first.Body)
		}
		before := [2]int{e.rows("time_entries"), e.rows("mileage_entries")}
		again := e.keyed(tc.path, tc.body, "key-1", e.alice)
		if again.Code != 201 || again.Header().Get("Idempotency-Replayed") != "true" || again.Body.String() != first.Body.String() ||
			again.Header().Get("Content-Type") != "application/json" {
			t.Fatalf("%s replay: %d %v %s", tc.path, again.Code, again.Header(), again.Body)
		}
		// A different body, even an invalid one, is a conflict.
		for _, body := range []string{" " + tc.body, `{}`} {
			rec := e.keyed(tc.path, body, "key-1", e.alice)
			expectStatus(t, rec, 409, "idempotency_key_reused")
			if !strings.Contains(rec.Body.String(), "This idempotency key was used with a different request.") {
				t.Fatal(rec.Body)
			}
		}
		if after := [2]int{e.rows("time_entries"), e.rows("mileage_entries")}; after != before {
			t.Fatalf("%s: %v became %v", tc.path, before, after)
		}
	}
	if a, m := e.rows("time_entries"), e.rows("mileage_entries"); a != 2 || m != 2 {
		t.Fatalf("%d %d", a, m)
	}

	// A failed request stores nothing, so the key stays free.
	expectStatus(t, e.keyed(e.base+"/time-entries", `{}`, "key-2", e.alice), 422, "validation_failed")
	expectStatus(t, e.keyed(e.base+"/time-entries", e.timeBody, "key-2", e.alice), 201, "")
	for _, key := range []string{strings.Repeat("a", 256), "has space", "tab\there", "é"} {
		expectStatus(t, e.keyed(e.base+"/time-entries", e.timeBody, key, e.alice), 400, "invalid_request")
	}
	expectStatus(t, e.keyed(e.base+"/time-entries", e.timeBody, strings.Repeat("a", 255), e.alice), 201, "")
	hr := httptest.NewRequest("POST", e.base+"/time-entries", strings.NewReader(e.timeBody))
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Origin", origin)
	hr.Header.Set("Idempotency-Key", "")
	hr.AddCookie(&http.Cookie{Name: cookieName, Value: e.alice})
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, hr)
	expectStatus(t, rec, 400, "invalid_request")

	// Another member of the organization has an independent key.
	e.add("example", "bob")
	other := e.keyed(e.base+"/time-entries", e.timeBody, "key-1", e.bob)
	if other.Code != 201 || other.Header().Get("Idempotency-Replayed") != "" {
		t.Fatalf("%d %s", other.Code, other.Body)
	}

	// An archived organization refuses before any replay.
	_, err := e.admin.SetArchived(context.Background(), "example", true)
	e.must(err)
	expectStatus(t, e.keyed(e.base+"/time-entries", e.timeBody, "key-1", e.alice), 409, "organization_archived")
	expectStatus(t, e.send("POST", e.base+"/registrations", reg, e.alice), 409, "organization_archived")
	// Reads and the export still work.
	expectStatus(t, e.send("GET", e.base+"/entries", "", e.alice), 200, "")
	expectStatus(t, e.send("GET", e.base+"/exports/entries.csv", "", e.alice), 200, "")
}

func TestArchivedOrganizationRefusesEntryWrites(t *testing.T) {
	e := newEntryEnv(t)
	id := e.create("/time-entries", e.timeBody)["id"].(string)
	mile := e.create("/mileage-entries", e.mileageBody)["id"].(string)
	_, err := e.admin.SetArchived(context.Background(), "example", true)
	e.must(err)
	for _, p := range []string{"/time-entries/" + id, "/mileage-entries/" + mile} {
		expectStatus(t, e.send("PATCH", e.base+p, `{"version":1}`, e.alice), 409, "organization_archived")
		expectStatus(t, e.send("DELETE", e.base+p+"?version=1", "", e.alice), 409, "organization_archived")
		expectStatus(t, e.send("POST", e.base+p+"/restore", `{"version":1}`, e.alice), 409, "organization_archived")
		expectStatus(t, e.send("GET", e.base+p, "", e.alice), 200, "")
	}
	expectStatus(t, e.send("GET", e.base+"/entries/time/"+id+"/history", "", e.alice), 200, "")
}
