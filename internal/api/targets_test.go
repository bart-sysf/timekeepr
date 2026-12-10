package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/ids"
)

func (e *reportEnv) setTarget(userID, body string) string {
	e.t.Helper()
	rec := e.send("PUT", e.base+"/annual-hours-targets/"+userID+"/2026", body, e.alice)
	if rec.Code != 200 {
		e.t.Fatalf("PUT target: %d %s", rec.Code, rec.Body)
	}
	return strings.TrimSpace(rec.Body.String())
}

func TestTargets(t *testing.T) {
	e := newReportEnv(t)
	item := func(userID, name string, former bool, target, actual, remaining, progress int) string {
		return fmt.Sprintf(`{"user":{"id":%q,"display_name":%q},"former_member":%t,"year":2026,"target_minutes":%d,"actual_minutes":%d,"remaining_minutes":%d,"progress_bp":%d}`,
			userID, name, former, target, actual, remaining, progress)
	}
	list := e.base + "/annual-hours-targets?year=2026"
	body := func(path, token string) string { return strings.TrimSpace(e.get(path, token).Body.String()) }
	if got := body(list, e.alice); got != `{"year":2026,"items":[]}` {
		t.Error(got)
	}

	alice := item(e.aliceID, "Alice Example", false, 72000, 390, 71610, 54)
	if got := e.setTarget(e.aliceID, `{"target_minutes":72000}`); got != alice {
		t.Error(got)
	}
	bob := item(e.bobID, "Bob Example", true, 60000, 120, 59880, 20)
	if got := e.setTarget(e.bobID, `{"target_minutes":60000}`); got != bob {
		t.Error(got)
	}
	both := `{"year":2026,"items":[` + alice + `,` + bob + `]}`
	if got := body(list, e.alice); got != both {
		t.Error(got)
	}
	if got := body(list+"&user_id="+e.bobID, e.alice); got != `{"year":2026,"items":[`+bob+`]}` {
		t.Error(got)
	}
	if got := e.bearer("GET", list, "", e.reports).Body.String(); strings.TrimSpace(got) != both {
		t.Error(got)
	}
	if got := e.bearer("GET", list, "", e.agent).Body.String(); strings.TrimSpace(got) != `{"year":2026,"items":[`+alice+`]}` {
		t.Error(got)
	}
	expectStatus(t, e.bearer("GET", list+"&user_id="+e.bobID, "", e.agent), http.StatusForbidden, "forbidden")
	for _, query := range []string{"", "?year=", "?year=1899", "?year=10000", "?year=next", "?year=2026&user_id=nope", "?year=2026&user_id="} {
		expectStatus(t, e.get(e.base+"/annual-hours-targets"+query, e.alice), http.StatusBadRequest, "invalid_request")
	}

	over := item(e.aliceID, "Alice Example", false, 300, 390, 0, 13000)
	if got := e.setTarget(e.aliceID, `{"target_minutes":300}`); got != over {
		t.Error(got)
	}
	events := func() int {
		var n int
		e.must(e.db.SQL().QueryRow("SELECT count(*) FROM audit_events WHERE action LIKE 'annual_hours_target.%'").Scan(&n))
		return n
	}
	before := events()
	if got := e.setTarget(e.aliceID, `{"target_minutes":300}`); got != over || events() != before {
		t.Error("unchanged value", got, events()-before)
	}

	// Tokens never write.
	mine := e.base + "/annual-hours-targets/" + e.aliceID + "/2026"
	for _, secret := range []string{e.agent, e.reports} {
		expectStatus(t, e.bearer("PUT", mine, `{"target_minutes":60}`, secret), http.StatusForbidden, "forbidden")
		expectStatus(t, e.bearer("DELETE", mine, "", secret), http.StatusForbidden, "forbidden")
	}
	crossOrigin := map[string]string{"Origin": "https://attacker.example.org", "Sec-Fetch-Site": "cross-site"}
	for _, method := range []string{"PUT", "DELETE"} {
		rec := e.do(req{method: method, path: mine, body: `{"target_minutes":60}`, cookie: e.alice, header: crossOrigin})
		expectStatus(t, rec, http.StatusForbidden, "")
	}

	rec := e.send("DELETE", mine, "", e.alice)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	expectStatus(t, e.send("DELETE", mine, "", e.alice), http.StatusNotFound, "not_found")

	var changes string
	e.must(e.db.SQL().QueryRow(`SELECT group_concat(action || ' ' || resource_id || ' ' || source || ' ' || changes, char(10) ORDER BY occurred_at, id)
		FROM audit_events WHERE action LIKE 'annual_hours_target.%'`).Scan(&changes))
	want := strings.Join([]string{
		"annual_hours_target.set " + e.aliceID + ` ui {"after":72000,"before":null,"year":2026}`,
		"annual_hours_target.set " + e.bobID + ` ui {"after":60000,"before":null,"year":2026}`,
		"annual_hours_target.set " + e.aliceID + ` ui {"after":300,"before":72000,"year":2026}`,
		"annual_hours_target.removed " + e.aliceID + ` ui {"after":null,"before":300,"year":2026}`,
	}, "\n")
	if changes != want {
		t.Errorf("audit:\n%s\nwant:\n%s", changes, want)
	}
}

func TestTargetCheckOrderAndValidation(t *testing.T) {
	e := newReportEnv(t)
	unknown := ids.New()
	path := func(userID, year string) string { return e.base + "/annual-hours-targets/" + userID + "/" + year }
	valid := `{"target_minutes":60}`
	for _, tc := range []struct {
		userID, year, body string
		status             int
		code, field        string
	}{
		{unknown, "2026", `{}`, 422, "validation_failed", "required"},
		{unknown, "2026", valid, 404, "not_found", ""},
		{e.carolID, "2026", valid, 404, "not_found", ""},
		{"nope", "2026", `{}`, 404, "not_found", ""},
		{e.aliceID, "1899", `{}`, 404, "not_found", ""},
		{e.aliceID, "10000", valid, 404, "not_found", ""},
		{e.aliceID, "next", valid, 404, "not_found", ""},
		{e.aliceID, "2026", ``, 400, "invalid_request", ""},
		{e.aliceID, "2026", `{"target_minutes":1.5}`, 400, "invalid_request", ""},
		{e.aliceID, "2026", `{"target_minutes":"60"}`, 400, "invalid_request", ""},
		{e.aliceID, "2026", `{"target_minutes":60,"year":2026}`, 400, "invalid_request", ""},
		{e.aliceID, "2026", `{"target_minutes":null}`, 422, "validation_failed", "required"},
		{e.aliceID, "2026", `{"target_minutes":0}`, 422, "validation_failed", "range"},
		{e.aliceID, "2026", `{"target_minutes":527041}`, 422, "validation_failed", "range"},
	} {
		rec := e.send("PUT", path(tc.userID, tc.year), tc.body, e.alice)
		if rec.Code != tc.status || errCode(t, rec) != tc.code ||
			(tc.field != "" && !strings.Contains(rec.Body.String(), `{"field":"target_minutes","code":"`+tc.field+`"}`)) {
			t.Errorf("%s/%s %s: %d %s", tc.userID, tc.year, tc.body, rec.Code, rec.Body)
		}
	}
	expectStatus(t, e.send("PUT", path(e.aliceID, "1900"), `{"target_minutes":527040}`, e.alice), 200, "")
	for _, p := range []string{path(unknown, "2026"), path("nope", "2026"), path(e.aliceID, "1899"), path(e.aliceID, "2026")} {
		expectStatus(t, e.send("DELETE", p, "", e.alice), 404, "not_found")
	}
	expectStatus(t, e.send("PUT", path(e.aliceID, "2026"), valid, ""), 401, "unauthenticated")

	// An archived organization is read-only, before the path is looked at.
	_, err := e.admin.SetArchived(context.Background(), "example", true)
	e.must(err)
	for _, p := range []string{path(e.aliceID, "1900"), path("nope", "1")} {
		expectStatus(t, e.send("PUT", p, `{}`, e.alice), 409, "organization_archived")
		expectStatus(t, e.send("DELETE", p, "", e.alice), 409, "organization_archived")
	}
	expectStatus(t, e.get(e.base+"/annual-hours-targets?year=1900", e.alice), 200, "")
}
