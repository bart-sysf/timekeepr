package api

import (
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
