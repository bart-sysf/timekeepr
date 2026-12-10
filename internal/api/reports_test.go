package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestReportRoutes(t *testing.T) {
	e := newTokenEnv(t)
	period := "date_from=2027-01-01&date_to=2027-01-31"
	summary, outstanding := e.base+"/reports/summary?"+period, e.base+"/reports/outstanding"

	// A session and agent-reports see everyone, an agent token its owner only.
	for name, tc := range map[string]struct {
		get                func(string) string
		minutes, outMinute string
		userID             string
	}{
		"session": {func(p string) string { return e.get(p, e.alice).Body.String() }, `"total_minutes":120`, `"time_minutes":120`, `"user_id":null`},
		"reports": {func(p string) string { return e.bearer("GET", p, "", e.reports).Body.String() }, `"total_minutes":120`, `"time_minutes":120`, `"user_id":null`},
		"agent":   {func(p string) string { return e.bearer("GET", p, "", e.agent).Body.String() }, `"total_minutes":60`, `"time_minutes":60`, `"user_id":"` + e.aliceID + `"`},
	} {
		got := tc.get(summary)
		if !strings.Contains(got, tc.minutes) || !strings.Contains(got, tc.userID) || !strings.Contains(got, `"date_from":"2027-01-01"`) {
			t.Errorf("%s summary: %s", name, got)
		}
		got = tc.get(outstanding)
		if !strings.Contains(got, tc.outMinute) || !strings.Contains(got, tc.userID) || !strings.Contains(got, `"oldest_work_date":"2027-01-15"`) {
			t.Errorf("%s outstanding: %s", name, got)
		}
	}
	bob := "user_id=" + e.bobID
	for _, path := range []string{summary + "&" + bob, outstanding + "?" + bob} {
		expectStatus(t, e.bearer("GET", path, "", e.agent), http.StatusForbidden, "forbidden")
		for _, rec := range []string{e.bearer("GET", path, "", e.reports).Body.String(), e.get(path, e.alice).Body.String()} {
			if !strings.Contains(rec, `"user_id":"`+e.bobID+`"`) {
				t.Error(path, rec)
			}
		}
	}

	for _, query := range []string{
		"", "date_from=2027-01-01", "date_to=2027-01-31", "date_from=2027-1-1&date_to=2027-01-31",
		"date_from=2027-01-02&date_to=2027-01-01", "date_from=&date_to=2027-01-31", period + "&user_id=nope",
	} {
		expectStatus(t, e.get(e.base+"/reports/summary?"+query, e.alice), http.StatusBadRequest, "invalid_request")
	}
	expectStatus(t, e.get(outstanding+"?user_id=nope", e.alice), http.StatusBadRequest, "invalid_request")
	rec := e.get(e.base+"/reports/summary?date_from=2026-01-01&date_to=2027-01-02", e.alice)
	expectStatus(t, rec, http.StatusUnprocessableEntity, "validation_failed")
	if !strings.Contains(rec.Body.String(), `{"field":"date_to","code":"range"}`) {
		t.Error(rec.Body)
	}
	expectStatus(t, e.get(e.base+"/reports/summary?date_from=2026-01-01&date_to=2027-01-01", e.alice), http.StatusOK, "")

	// Reports are per organization and need a login.
	for _, path := range []string{summary, outstanding} {
		expectStatus(t, e.get(path, ""), http.StatusUnauthorized, "unauthenticated")
		other := strings.Replace(path, e.orgA, e.orgB, 1)
		expectStatus(t, e.bearer("GET", other, "", e.reports), http.StatusNotFound, "not_found")
	}
}

// reportEnv is the synthetic first quarter of 2026: "example" with alice and
// bob, who leaves after his entries, and "sample" with alice and carol.
type reportEnv struct {
	*catalogEnv
	base                     string
	aliceID, bobID, carolID  string
	acme, mill               string
	shop, legacy, office     string
	dev, meet                string
	trip5, trip6, trip7      string
	theirProject, theirEntry string
	agent, reports           string
}

const quarterQuery = "date_from=2026-01-01&date_to=2026-03-31"

func newReportEnv(t *testing.T) *reportEnv {
	t.Helper()
	base := newEnv(t, origin)
	for _, name := range []string{"alice", "bob", "carol"} {
		base.user(name)
	}
	base.org("Example Company", "example")
	base.org("Sample Studio", "sample")
	for _, m := range [][2]string{{"example", "alice"}, {"example", "bob"}, {"sample", "alice"}, {"sample", "carol"}} {
		base.add(m[0], m[1])
	}
	e := &reportEnv{catalogEnv: &catalogEnv{env: base, alice: base.login("alice")}}
	for _, o := range decode(t, e.get("/organizations", e.alice))["items"].([]any) {
		o := o.(map[string]any)
		if o["slug"] == "example" {
			e.orgA = o["id"].(string)
		} else {
			e.orgB = o["id"].(string)
		}
	}
	e.base = "/organizations/" + e.orgA
	e.aliceID = decode(t, e.get("/me", e.alice))["id"].(string)
	e.bobID = decode(t, e.get("/me", base.login("bob")))["id"].(string)
	e.carolID = decode(t, e.get("/me", base.login("carol")))["id"].(string)

	id := func(path, body string) string { return e.create(path, body)["id"].(string) }
	e.acme = id("/customers", `{"name":"Acme Bakery"}`)
	e.mill = id("/customers", `{"name":"Old Mill Foods"}`)
	e.shop = id("/projects", `{"name":"Webshop rebuild","customer_id":"`+e.acme+`"}`)
	e.legacy = id("/projects", `{"name":"Legacy site","customer_id":"`+e.mill+`"}`)
	e.office = id("/projects", `{"name":"Administration"}`)
	e.dev, e.meet = id("/work-types", `{"name":"Development"}`), id("/work-types", `{"name":"Meetings"}`)

	work := func(user, project, date, workType string, minutes int) string {
		return id("/time-entries", fmt.Sprintf(`{"user_id":%q,"project_id":%q,"work_type_id":%q,"work_date":%q,"duration_minutes":%d,"description":"Work"}`,
			user, project, workType, date, minutes))
	}
	trip := func(user, project, date string, meters int, destination, purpose string, returnTrip bool) string {
		return id("/mileage-entries", fmt.Sprintf(`{"user_id":%q,"project_id":%q,"work_date":%q,"distance_meters":%d,"origin":"Office","destination":%q,"purpose":%q,"return_trip":%t}`,
			user, project, date, meters, destination, purpose, returnTrip))
	}
	processed := func(table, entry string) {
		_, err := e.db.SQL().Exec("UPDATE "+table+" SET processed_at = '2026-04-01T00:00:00.000Z', processed_by = ? WHERE id = ?", e.aliceID, entry)
		e.must(err)
	}
	deleted := func(kind, entry string) {
		expectStatus(t, e.send("DELETE", e.base+"/"+kind+"/"+entry+"?version=1", "", e.alice), 200, "")
	}
	processed("time_entries", work(e.aliceID, e.shop, "2026-01-12", e.dev, 240))
	work(e.aliceID, e.office, "2026-01-20", e.meet, 60)
	work(e.bobID, e.legacy, "2026-02-03", e.dev, 120)
	work(e.aliceID, e.shop, "2026-02-10", e.meet, 90)
	e.trip5 = trip(e.aliceID, e.shop, "2026-01-12", 64000, "Acme Bakery", "Sprint review", true)
	processed("mileage_entries", e.trip5)
	e.trip6 = trip(e.aliceID, e.office, "2026-02-17", 12500, "Post office", "Mail", false)
	e.trip7 = trip(e.bobID, e.legacy, "2026-02-03", 30250, "Old Mill", "Data migration", false)
	deleted("time-entries", work(e.aliceID, e.shop, "2026-02-11", e.dev, 30))
	deleted("mileage-entries", trip(e.aliceID, e.shop, "2026-03-02", 1000, "Station", "Visit", false))
	work(e.aliceID, e.shop, "2025-12-31", e.dev, 45)

	their := func(path, body string) string {
		rec := e.send("POST", "/organizations/"+e.orgB+path, body, e.alice)
		expectStatus(t, rec, 201, "")
		return decode(t, rec)["id"].(string)
	}
	e.theirProject = their("/projects", `{"name":"Sample project"}`)
	theirType := their("/work-types", `{"name":"Development"}`)
	e.theirEntry = their("/time-entries", fmt.Sprintf(`{"project_id":%q,"work_type_id":%q,"work_date":"2026-01-12","duration_minutes":120,"description":"Work"}`,
		e.theirProject, theirType))

	expectStatus(t, e.send("POST", e.base+"/projects/"+e.legacy+"/archive", `{"version":1}`, e.alice), 200, "")
	expectStatus(t, e.send("POST", e.base+"/customers/"+e.mill+"/archive", `{"version":1}`, e.alice), 200, "")
	_, err := e.admin.RemoveMember(context.Background(), "example", "bob")
	e.must(err)
	e.agent = e.create("/api-tokens", `{"label":"agent","preset":"agent","expires_in_days":90}`)["secret"].(string)
	e.reports = e.create("/api-tokens", `{"label":"reports","preset":"agent-reports","expires_in_days":90}`)["secret"].(string)
	return e
}

func TestReportsWorkedExample(t *testing.T) {
	e := newReportEnv(t)
	body := func(path string) string {
		t.Helper()
		rec := e.get(e.base+path, e.alice)
		expectStatus(t, rec, 200, "")
		return strings.TrimSpace(rec.Body.String())
	}
	const (
		allTime = `{"total_minutes":510,"billable_minutes":450,"non_billable_minutes":60,"processed_minutes":240,"unprocessed_minutes":210}`
		allKM   = `{"total_meters":106750,"billable_meters":94250,"non_billable_meters":12500,"processed_meters":64000,"unprocessed_meters":30250}`
	)
	group := func(key, name string, archived bool, tm, tb, tn, tp, tu, mm, mb, mn, mp, mu int, bp string) string {
		return fmt.Sprintf(`{"key":%q,"name":%q,"archived":%t,"customer":null,`+
			`"time":{"total_minutes":%d,"billable_minutes":%d,"non_billable_minutes":%d,"processed_minutes":%d,"unprocessed_minutes":%d},`+
			`"mileage":{"total_meters":%d,"billable_meters":%d,"non_billable_meters":%d,"processed_meters":%d,"unprocessed_meters":%d},"utilization_bp":%s}`,
			key, name, archived, tm, tb, tn, tp, tu, mm, mb, mn, mp, mu, bp)
	}
	want := `{"date_from":"2026-01-01","date_to":"2026-03-31","user_id":null,"group_by":"customer","mileage_excluded":false,` +
		`"totals":{"time":` + allTime + `,"mileage":` + allKM + `,"utilization_bp":8824},"groups":[` + strings.Join([]string{
		group(e.acme, "Acme Bakery", false, 330, 330, 0, 240, 90, 64000, 64000, 0, 64000, 0, "10000"),
		group(e.mill, "Old Mill Foods", true, 120, 120, 0, 0, 120, 30250, 30250, 0, 0, 30250, "10000"),
		group("none", "", false, 60, 0, 60, 0, 0, 12500, 0, 12500, 0, 0, "0"),
	}, ",") + `]}`
	if got := body("/reports/breakdown?group_by=customer&" + quarterQuery); got != want {
		t.Errorf("customer:\ngot  %s\nwant %s", got, want)
	}
	// The totals are the summary's.
	summary := body("/reports/summary?" + quarterQuery)
	if !strings.Contains(summary, `"time":`+allTime+`,"mileage":`+allKM) {
		t.Error(summary)
	}
	for groupBy, parts := range map[string][]string{
		"month": {`"key":"2026-03","name":"2026-03","archived":false,"customer":null,"time":{"total_minutes":0,`, `"utilization_bp":null}]}`},
		"project": {`"name":"Legacy site","archived":true,"customer":{"id":"` + e.mill + `","name":"Old Mill Foods","archived":true}`,
			`"name":"Administration","archived":false,"customer":null`},
		"work_type": {`"mileage_excluded":true`, `"mileage":{"total_meters":0,`, `"key":"` + e.meet + `","name":"Meetings"`, `"utilization_bp":6000}]}`},
		"user":      {`"name":"Alice Example","archived":false`, `"utilization_bp":8462`, `"name":"Bob Example","archived":true`},
	} {
		got := body("/reports/breakdown?group_by=" + groupBy + "&" + quarterQuery)
		for _, part := range parts {
			if !strings.Contains(got, part) {
				t.Errorf("%s misses %s: %s", groupBy, part, got)
			}
		}
		if strings.Contains(got, e.theirProject) || strings.Contains(got, e.carolID) {
			t.Errorf("%s: foreign data %s", groupBy, got)
		}
	}
	unprocessed := body("/reports/breakdown?group_by=customer&state=unprocessed&" + quarterQuery)
	if !strings.Contains(unprocessed, `"totals":{"time":{"total_minutes":210,`) || !strings.Contains(unprocessed, `"total_meters":30250`) ||
		strings.Contains(unprocessed, `"key":"none"`) {
		t.Error(unprocessed)
	}

	alice := `"user":{"id":"` + e.aliceID + `","display_name":"Alice Example"}`
	wantLog := fmt.Sprintf(`{"date_from":"2026-01-01","date_to":"2026-03-31","user_id":%q,"trip_count":2,"total_meters":76500,`+
		`"months":[{"month":"2026-01","trip_count":1,"total_meters":64000},{"month":"2026-02","trip_count":1,"total_meters":12500},{"month":"2026-03","trip_count":0,"total_meters":0}],`+
		`"trips":[{"id":%q,"work_date":"2026-01-12",%s,"origin":"Office","destination":"Acme Bakery","return_trip":true,"purpose":"Sprint review","distance_meters":64000,`+
		`"project":{"id":%q,"name":"Webshop rebuild","archived":false},"customer":{"id":%q,"name":"Acme Bakery","archived":false},"billable":true,"state":"processed"},`+
		`{"id":%q,"work_date":"2026-02-17",%s,"origin":"Office","destination":"Post office","return_trip":false,"purpose":"Mail","distance_meters":12500,`+
		`"project":{"id":%q,"name":"Administration","archived":false},"customer":null,"billable":false,"state":"non_billable"}]}`,
		e.aliceID, e.trip5, alice, e.shop, e.acme, e.trip6, alice, e.office)
	if got := body("/reports/trip-log?user_id=" + e.aliceID + "&" + quarterQuery); got != wantLog {
		t.Errorf("trip log:\ngot  %s\nwant %s", got, wantLog)
	}
	everyone := body("/reports/trip-log?" + quarterQuery)
	five, seven, six := strings.Index(everyone, e.trip5), strings.Index(everyone, e.trip7), strings.Index(everyone, e.trip6)
	if five < 0 || seven < five || six < seven || !strings.Contains(everyone, `"trip_count":3,"total_meters":106750`) ||
		!strings.Contains(everyone, `{"month":"2026-02","trip_count":2,"total_meters":42750}`) {
		t.Error(everyone)
	}

	download := func(path, filename, want string) {
		t.Helper()
		rec := e.get(e.base+path, e.alice)
		if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/csv; charset=utf-8" || rec.Header().Get("Cache-Control") != "no-store" ||
			rec.Header().Get("Content-Disposition") != `attachment; filename="`+filename+`"` {
			t.Errorf("%s: %d %v", path, rec.Code, rec.Header())
		}
		if rec.Body.String() != "\ufeff"+want {
			t.Errorf("%s:\ngot  %q\nwant %q", path, rec.Body.String(), want)
		}
	}
	download("/exports/breakdown.csv?group_by=customer&"+quarterQuery, "timekeepr-breakdown-customer-example-20260101-20260331.csv", strings.Join([]string{
		"row_type,group_by,key,name,archived,customer,time_minutes,billable_minutes,non_billable_minutes,processed_minutes,unprocessed_minutes,distance_meters,distance_km,billable_meters,non_billable_meters,processed_meters,unprocessed_meters,utilization_percent",
		"group,customer," + e.acme + ",Acme Bakery,false,,330,330,0,240,90,64000,64,64000,0,64000,0,100.00",
		"group,customer," + e.mill + ",Old Mill Foods,true,,120,120,0,0,120,30250,30.25,30250,0,0,30250,100.00",
		"group,customer,none,,false,,60,0,60,0,0,12500,12.5,0,12500,0,0,0.00",
		"total,customer,,,,,510,450,60,240,210,106750,106.75,94250,12500,64000,30250,88.24",
		"",
	}, "\r\n"))
	download("/exports/trip-log.csv?user_id="+e.aliceID+"&"+quarterQuery, "timekeepr-trip-log-example-20260101-20260331.csv", strings.Join([]string{
		"row_type,month,work_date,user,origin,destination,return_trip,purpose,distance_meters,distance_km,project,customer,billable,state,entry_id",
		"trip,2026-01,2026-01-12,Alice Example,Office,Acme Bakery,true,Sprint review,64000,64,Webshop rebuild,Acme Bakery,true,processed," + e.trip5,
		"month_total,2026-01,,,,,,,64000,64,,,,,",
		"trip,2026-02,2026-02-17,Alice Example,Office,Post office,false,Mail,12500,12.5,Administration,,false,non_billable," + e.trip6,
		"month_total,2026-02,,,,,,,12500,12.5,,,,,",
		"month_total,2026-03,,,,,,,0,0,,,,,",
		"period_total,,,,,,,,76500,76.5,,,,,",
		"",
	}, "\r\n"))

	// A text that a spreadsheet would read as a formula is quoted.
	e.create("/mileage-entries", `{"project_id":"`+e.shop+`","work_date":"2026-05-04","distance_meters":10,"origin":"Office","destination":"Depot","purpose":"=1+1"}`)
	rec := e.get(e.base+"/exports/trip-log.csv?date_from=2026-05-01&date_to=2026-05-31", e.alice)
	if !strings.Contains(rec.Body.String(), ",Depot,false,'=1+1,10,0.01,") {
		t.Errorf("%q", rec.Body)
	}
}

func TestBreakdownParams(t *testing.T) {
	e := newReportEnv(t)
	for _, path := range []string{"/reports/breakdown?", "/exports/breakdown.csv?"} {
		path = e.base + path
		valid := "group_by=customer&" + quarterQuery
		for _, query := range []string{
			quarterQuery, "group_by=&" + quarterQuery, "group_by=week&" + quarterQuery,
			"group_by=month&date_from=2026-01-01", "group_by=month&date_to=2026-03-31",
			"group_by=month&date_from=2026-1-1&date_to=2026-03-31", "group_by=month&date_from=2026-02-01&date_to=2026-01-01",
			valid + "&user_id=nope", valid + "&customer_id=x", valid + "&project_id=none", valid + "&work_type_id=x", valid + "&state=open", valid + "&kind=week",
			valid + "&q=", valid + "&limit=1", valid + "&offset=0", valid + "&sort=date_asc",
			"group_by=work_type&kind=mileage&" + quarterQuery, valid + "&kind=mileage&work_type_id=" + e.dev,
		} {
			rec := e.get(path+query, e.alice)
			if rec.Code != 400 || errCode(t, rec) != "invalid_request" {
				t.Errorf("%s%s: %d %s", path, query, rec.Code, rec.Body)
			}
		}
		rec := e.get(path+"group_by=month&date_from=2026-01-01&date_to=2027-01-02", e.alice)
		expectStatus(t, rec, 422, "validation_failed")
		if !strings.Contains(rec.Body.String(), `{"field":"date_to","code":"range"}`) {
			t.Error(rec.Body)
		}
		for _, query := range []string{
			valid + "&kind=mileage", valid + "&kind=time&work_type_id=" + e.dev, "group_by=work_type&kind=time&" + quarterQuery,
			valid + "&customer_id=none&project_id=" + e.office + "&state=billable&user_id=" + e.bobID,
		} {
			expectStatus(t, e.get(path+query, e.alice), 200, "")
		}
		expectStatus(t, e.get(path+valid, ""), 401, "unauthenticated")
	}
}

func TestTripLogParams(t *testing.T) {
	e := newReportEnv(t)
	for _, path := range []string{"/reports/trip-log?", "/exports/trip-log.csv?"} {
		path = e.base + path
		queries := []string{"", "date_from=2026-01-01", "date_to=2026-03-31", "date_from=x&date_to=2026-03-31",
			"date_from=2026-02-01&date_to=2026-01-01", quarterQuery + "&user_id=nope"}
		for _, extra := range []string{"q=", "limit=1", "offset=0", "sort=date_asc", "kind=mileage", "customer_id=none",
			"project_id=" + e.shop, "work_type_id=" + e.dev, "state=processed"} {
			queries = append(queries, quarterQuery+"&"+extra)
		}
		for _, query := range queries {
			rec := e.get(path+query, e.alice)
			if rec.Code != 400 || errCode(t, rec) != "invalid_request" {
				t.Errorf("%s%s: %d %s", path, query, rec.Code, rec.Body)
			}
		}
		rec := e.get(path+"date_from=2026-01-01&date_to=2027-01-02", e.alice)
		expectStatus(t, rec, 422, "validation_failed")
		if !strings.Contains(rec.Body.String(), `{"field":"date_to","code":"range"}`) {
			t.Error(rec.Body)
		}
		expectStatus(t, e.get(path+quarterQuery, ""), 401, "unauthenticated")
	}
}

func TestReportExportsBeforeFirstByte(t *testing.T) {
	e := newReportEnv(t)
	for _, path := range []string{"/exports/breakdown.csv?group_by=month&", "/exports/trip-log.csv?"} {
		for _, rec := range []struct {
			query, secret string
			status        int
			code          string
		}{
			{"date_from=2026-01-01&date_to=2027-01-02", e.reports, 422, "validation_failed"},
			{quarterQuery + "&user_id=" + e.bobID, e.agent, 403, "forbidden"},
		} {
			got := e.bearer("GET", e.base+path+rec.query, "", rec.secret)
			expectStatus(t, got, rec.status, rec.code)
			if got.Header().Get("Content-Type") != "application/json" || got.Header().Get("Content-Disposition") != "" {
				t.Error(path, got.Header())
			}
		}
	}
}

func TestReportTokens(t *testing.T) {
	e := newReportEnv(t)
	for _, path := range []string{"/reports/breakdown?group_by=user&", "/reports/trip-log?", "/exports/breakdown.csv?group_by=user&", "/exports/trip-log.csv?"} {
		path = e.base + path + quarterQuery
		own := e.bearer("GET", path, "", e.agent)
		expectStatus(t, own, 200, "")
		if !strings.Contains(own.Body.String(), "Alice Example") || strings.Contains(own.Body.String(), "Bob Example") {
			t.Error("agent", path, own.Body)
		}
		all := e.bearer("GET", path, "", e.reports)
		expectStatus(t, all, 200, "")
		if !strings.Contains(all.Body.String(), "Bob Example") {
			t.Error("reports", path, all.Body)
		}
		expectStatus(t, e.bearer("GET", path+"&user_id="+e.bobID, "", e.agent), 403, "forbidden")
		expectStatus(t, e.bearer("GET", strings.Replace(path, e.orgA, e.orgB, 1), "", e.reports), 404, "not_found")
	}
}

func TestMembersIncludeRemoved(t *testing.T) {
	e := newReportEnv(t)
	alice := `{"id":"` + e.aliceID + `","username":"alice","display_name":"Alice Example","disabled":false,"removed":false}`
	bob := `{"id":"` + e.bobID + `","username":"bob","display_name":"Bob Example","disabled":false,"removed":true}`
	for query, want := range map[string]string{
		"":                       alice,
		"?include_removed=false": alice,
		"?include_removed=true":  alice + "," + bob,
	} {
		if got := strings.TrimSpace(e.get(e.base+"/members"+query, e.alice).Body.String()); got != `{"items":[`+want+`]}` {
			t.Errorf("%q: %s", query, got)
		}
	}
	for _, v := range []string{"", "1", "TRUE", "yes"} {
		expectStatus(t, e.get(e.base+"/members?include_removed="+v, e.alice), 400, "invalid_request")
	}
	expectStatus(t, e.bearer("GET", e.base+"/members?include_removed=true", "", e.agent), 403, "forbidden")
	expectStatus(t, e.bearer("GET", e.base+"/members?include_removed=true", "", e.reports), 200, "")
}
