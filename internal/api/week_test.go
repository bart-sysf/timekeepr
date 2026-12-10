package api

import (
	"encoding/json"
	"strings"
	"testing"
)

type weekBody struct {
	Start string
	User  struct{ ID string }
	Rows  []struct {
		Total int64 `json:"total_minutes"`
	} `json:"time_rows"`
	Totals struct {
		Time    int64 `json:"time_minutes"`
		Mileage int64 `json:"mileage_meters"`
	}
}

func (e *entryEnv) week(path, token string) weekBody {
	e.t.Helper()
	rec := e.send("GET", path, "", token)
	if rec.Code != 200 {
		e.t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body)
	}
	var out weekBody
	e.must(json.Unmarshal(rec.Body.Bytes(), &out))
	return out
}

func TestWeekRoute(t *testing.T) {
	e := newEntryEnv(t)
	entry := e.create("/time-entries", e.timeBody)
	e.create("/mileage-entries", e.mileageBody)
	alice := entry["user"].(map[string]any)["id"].(string)
	var bob string
	e.must(e.db.SQL().QueryRow("SELECT id FROM users WHERE username = 'bob'").Scan(&bob))
	week := e.base + "/week"

	got := e.week(week+"?start=2027-01-11", e.alice)
	if got.User.ID != alice || len(got.Rows) != 1 || got.Rows[0].Total != 60 {
		t.Fatalf("%+v", got)
	}
	var list struct {
		Totals struct {
			Time    int64 `json:"time_minutes"`
			Mileage int64 `json:"mileage_meters"`
		}
	}
	rec := e.send("GET", e.base+"/entries?user_id="+alice+"&date_from=2027-01-11&date_to=2027-01-17", "", e.alice)
	e.must(json.Unmarshal(rec.Body.Bytes(), &list))
	if got.Totals.Time != list.Totals.Time || got.Totals.Mileage != list.Totals.Mileage || list.Totals.Mileage != 1000 {
		t.Fatalf("week %+v, list %+v", got.Totals, list.Totals)
	}
	// Both parameters are optional.
	if now := e.week(week, e.alice); now.User.ID != alice || now.Start == "" {
		t.Fatalf("%+v", now)
	}

	for _, query := range []string{"start=2027-01-12", "start=soon", "start=", "start=2099-12-28", "start=1999-12-27", "user_id=nope", "user_id="} {
		expectStatus(t, e.send("GET", week+"?"+query, "", e.alice), 400, "invalid_request")
	}
	// A member of another organization only, a non-member and no session.
	expectStatus(t, e.send("GET", week+"?user_id="+bob, "", e.alice), 404, "not_found")
	expectStatus(t, e.send("GET", week, "", e.bob), 404, "not_found")
	expectStatus(t, e.send("GET", week, "", ""), 401, "unauthenticated")

	// The same member's week in another organization stays empty.
	e.add("sample", "alice")
	rec = e.send("GET", "/organizations/"+e.orgB+"/week?start=2027-01-11", "", e.alice)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"time_rows":[],"mileage_rows":[]`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
