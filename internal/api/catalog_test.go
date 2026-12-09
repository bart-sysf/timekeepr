package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

type catalogEnv struct {
	*env
	orgA, orgB, alice, bob string
}

func newCatalogEnv(t *testing.T) *catalogEnv {
	t.Helper()
	e := newEnv(t, origin)
	e.user("alice")
	e.user("bob")
	e.org("Example Company", "example")
	e.org("Sample Studio", "sample")
	e.add("example", "alice")
	e.add("sample", "bob")
	c := &catalogEnv{env: e, alice: e.login("alice"), bob: e.login("bob")}
	for _, tok := range []string{c.alice, c.bob} {
		var l struct{ Items []struct{ ID, Slug string } }
		rec := e.get("/organizations", tok)
		if err := json.Unmarshal(rec.Body.Bytes(), &l); err != nil || len(l.Items) != 1 {
			t.Fatalf("%s %v", rec.Body, err)
		}
		if l.Items[0].Slug == "example" {
			c.orgA = l.Items[0].ID
		} else {
			c.orgB = l.Items[0].ID
		}
	}
	return c
}

func (c *catalogEnv) send(method, path, body, token string) *httptest.ResponseRecorder {
	return c.do(req{method: method, path: path, body: body, cookie: token})
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("%d %q: %v", rec.Code, rec.Body, err)
	}
	return m
}

func (c *catalogEnv) create(path, body string) map[string]any {
	c.t.Helper()
	rec := c.send("POST", "/organizations/"+c.orgA+path, body, c.alice)
	if rec.Code != 201 {
		c.t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body)
	}
	return decode(c.t, rec)
}

func TestCatalogRoutesAreIsolatedPerOrganization(t *testing.T) {
	c := newCatalogEnv(t)
	cust := c.create("/customers", `{"name":"Example Customer"}`)
	proj := c.create("/projects", fmt.Sprintf(`{"name":"Website maintenance","customer_id":%q}`, cust["id"]))
	wt := c.create("/work-types", `{"name":"Development"}`)
	route := c.create("/routes", `{"name":"Office","origin":"A","destination":"B","distance_meters":5000}`)
	base := "/organizations/" + c.orgA
	other := "/organizations/" + c.orgB

	// A non-member sees 404 on every route of the organization.
	for _, p := range []string{"/customers", "/projects", "/work-types", "/routes",
		"/customers/" + cust["id"].(string), "/projects/" + proj["id"].(string), "/projects/" + proj["id"].(string) + "/work-type-rules",
		"/work-types/" + wt["id"].(string), "/routes/" + route["id"].(string)} {
		expectStatus(t, c.send("GET", base+p, "", c.bob), 404, "not_found")
	}
	expectStatus(t, c.send("POST", base+"/customers", `{"name":"x"}`, c.bob), 404, "not_found")
	expectStatus(t, c.send("PATCH", base, `{"version":1}`, c.bob), 404, "not_found")

	// Records of another organization are 404 through one's own organization.
	for _, p := range []string{"/customers/" + cust["id"].(string), "/projects/" + proj["id"].(string), "/projects/" + proj["id"].(string) + "/work-type-rules",
		"/work-types/" + wt["id"].(string), "/routes/" + route["id"].(string)} {
		expectStatus(t, c.send("GET", other+p, "", c.bob), 404, "not_found")
	}
	expectStatus(t, c.send("PATCH", other+"/customers/"+cust["id"].(string), `{"version":1,"name":"x"}`, c.bob), 404, "not_found")
	expectStatus(t, c.send("POST", other+"/customers/"+cust["id"].(string)+"/archive", `{"version":1}`, c.bob), 404, "not_found")
	expectStatus(t, c.send("PUT", other+"/projects/"+proj["id"].(string)+"/work-type-rules/"+wt["id"].(string), `{"version":1,"billable":false}`, c.bob), 404, "not_found")

	// Body references into another organization are 422 unavailable, path IDs 404.
	rec := c.send("POST", other+"/projects", fmt.Sprintf(`{"name":"P","customer_id":%q}`, cust["id"]), c.bob)
	expectStatus(t, rec, 422, "validation_failed")
	if !strings.Contains(rec.Body.String(), `{"field":"customer_id","code":"unavailable"}`) {
		t.Fatal(rec.Body)
	}
	rec = c.send("POST", other+"/routes", fmt.Sprintf(`{"name":"R","origin":"A","destination":"B","distance_meters":1,"default_project_id":%q}`, proj["id"]), c.bob)
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), `{"field":"default_project_id","code":"unavailable"}`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	expectStatus(t, c.send("GET", other+"/customers", "", c.bob), 200, "")
	if rec := c.send("GET", other+"/customers", "", c.bob); !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatal(rec.Body)
	}
}

func TestCatalogRequestRules(t *testing.T) {
	c := newCatalogEnv(t)
	base := "/organizations/" + c.orgA
	cust := c.create("/customers", `{"name":"Example Customer","notes":"hi"}`)
	if cust["version"].(float64) != 1 || cust["archived"] != false || cust["active_project_count"].(float64) != 0 {
		t.Fatalf("%v", cust)
	}
	id := cust["id"].(string)

	// version is required on every update, archive and restore.
	for _, tc := range [][2]string{{"PATCH", "/customers/" + id}, {"POST", "/customers/" + id + "/archive"}, {"POST", "/customers/" + id + "/restore"}} {
		rec := c.send(tc[0], base+tc[1], `{}`, c.alice)
		if rec.Code != 422 || !strings.Contains(rec.Body.String(), `{"field":"version","code":"required"}`) {
			t.Fatalf("%v: %d %s", tc, rec.Code, rec.Body)
		}
	}
	// Unknown fields and malformed bodies are 400.
	expectStatus(t, c.send("PATCH", base+"/customers/"+id, `{"version":1,"color":"red"}`, c.alice), 400, "invalid_request")
	expectStatus(t, c.send("PATCH", base, `{"version":1,"name":"x"}`, c.alice), 400, "invalid_request")
	// Stale version.
	rec := c.send("PATCH", base+"/customers/"+id, `{"version":9,"name":"Renamed"}`, c.alice)
	expectStatus(t, rec, 409, "version_conflict")
	if !strings.Contains(rec.Body.String(), "This record was changed by someone else.") {
		t.Fatal(rec.Body)
	}
	// Duplicate name carries the field error.
	rec = c.send("POST", base+"/customers", `{"name":" EXAMPLE customer"}`, c.alice)
	expectStatus(t, rec, 409, "name_taken")
	if !strings.Contains(rec.Body.String(), `"fields":[{"field":"name","code":"taken"}]`) {
		t.Fatal(rec.Body)
	}
	// A PATCH that changes nothing keeps the version.
	rec = c.send("PATCH", base+"/customers/"+id, `{"version":1,"name":"Example Customer"}`, c.alice)
	if m := decode(t, rec); rec.Code != 200 || m["version"].(float64) != 1 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = c.send("PATCH", base+"/customers/"+id, `{"version":1,"name":"Renamed"}`, c.alice)
	if m := decode(t, rec); rec.Code != 200 || m["version"].(float64) != 2 || m["name"] != "Renamed" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	// Cascade archive needs the explicit choice.
	c.create("/projects", fmt.Sprintf(`{"name":"P","customer_id":%q}`, id))
	expectStatus(t, c.send("POST", base+"/customers/"+id+"/archive", `{"version":2}`, c.alice), 409, "customer_has_active_projects")
	rec = c.send("POST", base+"/customers/"+id+"/archive", `{"version":2,"archive_projects":true}`, c.alice)
	if m := decode(t, rec); rec.Code != 200 || m["archived"] != true || m["version"].(float64) != 3 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	expectStatus(t, c.send("PATCH", base+"/customers/"+id, `{"version":3,"name":"x"}`, c.alice), 409, "customer_archived")

	// Query parameters.
	for _, q := range []string{"status=gone", "limit=0", "limit=501", "limit=x", "offset=-1", "offset=x", "customer_id=zzz"} {
		path := base + "/customers?" + q
		if strings.HasPrefix(q, "customer_id") {
			path = base + "/projects?" + q
		}
		expectStatus(t, c.send("GET", path, "", c.alice), 400, "invalid_request")
	}
	rec = c.send("GET", base+"/projects?status=all&customer_id=0193c1d0-9999-7aaa-8bbb-000000000999", "", c.alice)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"items":[]`) || !strings.Contains(rec.Body.String(), `"next_offset":null`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = c.send("GET", base+"/projects?customer_id=none&status=all", "", c.alice)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestCatalogWritesNeedAWritableOrganization(t *testing.T) {
	c := newCatalogEnv(t)
	base := "/organizations/" + c.orgA
	cust := c.create("/customers", `{"name":"Example Customer"}`)
	_, err := c.admin.SetArchived(context.Background(), "example", true)
	c.must(err)
	id := cust["id"].(string)
	for _, tc := range [][3]string{
		{"POST", "/customers", `{"name":"x"}`}, {"PATCH", "/customers/" + id, `{"version":1,"name":"x"}`},
		{"POST", "/customers/" + id + "/archive", `{"version":1}`}, {"POST", "/projects", `{"name":"x"}`},
		{"POST", "/work-types", `{"name":"x"}`}, {"POST", "/routes", `{}`}, {"PUT", "/projects/" + id + "/work-type-rules/" + id, `{"version":1,"billable":null}`},
		{"PATCH", "", `{"version":1,"timezone":"Europe/London"}`},
	} {
		expectStatus(t, c.send(tc[0], base+tc[1], tc[2], c.alice), 409, "organization_archived")
	}
	for _, p := range []string{"/customers", "/customers/" + id, "/projects", "/work-types", "/routes"} {
		expectStatus(t, c.send("GET", base+p, "", c.alice), 200, "")
	}
}

func TestPatchOrganizationTimezone(t *testing.T) {
	c := newCatalogEnv(t)
	base := "/organizations/" + c.orgA
	rec := c.send("PATCH", base, `{"version":1,"timezone":"Europe/London"}`, c.alice)
	if m := decode(t, rec); rec.Code != 200 || m["timezone"] != "Europe/London" || m["version"].(float64) != 2 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rec = c.send("PATCH", base, `{"version":2,"timezone":"Mars/Base"}`, c.alice)
	if rec.Code != 422 || !strings.Contains(rec.Body.String(), `{"field":"timezone","code":"invalid"}`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	expectStatus(t, c.send("PATCH", base, `{"version":1,"timezone":"Europe/Paris"}`, c.alice), 409, "version_conflict")
	rec = c.send("PATCH", base, `{"version":2}`, c.alice)
	if m := decode(t, rec); rec.Code != 200 || m["version"].(float64) != 2 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	expectStatus(t, c.send("PATCH", base, `{"timezone":"Europe/Paris"}`, c.alice), 422, "validation_failed")
	if got := decode(t, c.get(base, c.alice)); got["version"].(float64) != 2 || got["timezone"] != "Europe/London" {
		t.Fatalf("%v", got)
	}
}

// TestCatalogAcceptance is the M2 roadmap scenario over HTTP with two organizations.
func TestCatalogAcceptance(t *testing.T) {
	c := newCatalogEnv(t)
	base := "/organizations/" + c.orgA
	str := func(m map[string]any, k string) string { return m[k].(string) }

	customer := c.create("/customers", `{"name":"Example Customer"}`)
	billable := c.create("/projects", fmt.Sprintf(`{"name":"Website maintenance","customer_id":%q}`, customer["id"]))
	internal := c.create("/projects", `{"name":"Internal administration"}`)
	if billable["time_billable_default"] != true || billable["mileage_billable_default"] != true ||
		internal["time_billable_default"] != false || internal["customer"] != nil {
		t.Fatalf("%v %v", billable, internal)
	}
	dev := c.create("/work-types", `{"name":"Development"}`)
	meet := c.create("/work-types", `{"name":"Meetings"}`)

	rec := c.send("PUT", base+"/projects/"+str(billable, "id")+"/work-type-rules/"+str(meet, "id"), `{"version":1,"billable":false}`, c.alice)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	rules := decode(t, rec)
	items := rules["items"].([]any)
	d, m := items[0].(map[string]any), items[1].(map[string]any)
	if rules["project_version"].(float64) != 2 || d["work_type"].(map[string]any)["name"] != "Development" || d["effective_billable"] != true || d["override"] != nil ||
		m["work_type"].(map[string]any)["name"] != "Meetings" || m["effective_billable"] != false || m["override"] != false {
		t.Fatalf("%s", rec.Body)
	}
	_ = dev

	r1 := c.create("/routes", fmt.Sprintf(`{"name":"Office – Example Customer","origin":"Office","destination":"Example Customer","distance_meters":32500,"default_project_id":%q}`, billable["id"]))
	c.create("/routes", `{"name":"Office – Station","origin":"Office","destination":"Station","distance_meters":4200}`)
	if r1["distance_meters"].(float64) != 32500 || r1["default_project"].(map[string]any)["name"] != "Website maintenance" {
		t.Fatalf("%v", r1)
	}

	rec = c.send("POST", base+"/projects/"+str(internal, "id")+"/archive", `{"version":1}`, c.alice)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got := c.send("GET", base+"/projects", "", c.alice).Body.String(); strings.Contains(got, "Internal administration") || !strings.Contains(got, "Website maintenance") {
		t.Fatal(got)
	}
	if got := c.send("GET", base+"/projects?status=all", "", c.alice).Body.String(); !strings.Contains(got, "Internal administration") {
		t.Fatal(got)
	}
	if rec := c.send("GET", base+"/projects/"+str(internal, "id"), "", c.alice); rec.Code != 200 || decode(t, rec)["archived"] != true {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}

	// A member of the other organization gets 404 on all of them.
	for _, path := range []string{"/customers/" + str(customer, "id"), "/projects/" + str(billable, "id"), "/projects/" + str(internal, "id"),
		"/work-types/" + str(dev, "id"), "/work-types/" + str(meet, "id"), "/routes/" + str(r1, "id"),
		"/projects/" + str(billable, "id") + "/work-type-rules"} {
		expectStatus(t, c.send("GET", "/organizations/"+c.orgB+path, "", c.bob), 404, "not_found")
		expectStatus(t, c.send("GET", base+path, "", c.bob), 404, "not_found")
	}

	// Direct SQL with a cross-organization reference is rejected by SQLite.
	_, err := c.db.SQL().Exec(`INSERT INTO routes (id, organization_id, name, name_key, origin, destination, distance_meters, default_project_id,
		created_at, created_by, created_source, updated_at, updated_by, updated_source)
		SELECT 'x1', ?, 'Cross', 'cross', 'A', 'B', 10, ?, created_at, created_by, created_source, updated_at, updated_by, updated_source FROM routes LIMIT 1`, c.orgB, str(billable, "id"))
	if err == nil || !strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
		t.Fatalf("got %v", err)
	}
}
