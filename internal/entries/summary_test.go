package entries

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

// workedExample is the synthetic December 2026 of the summary rules.
type workedExample struct {
	*env
	cust          catalog.Customer
	shop, backend catalog.Project
}

func newWorkedExample(t *testing.T) *workedExample {
	t.Helper()
	e := &workedExample{env: newEnv(t)}
	var err error
	e.cust, err = e.cat.CreateCustomer(e.ctx, e.org.ID, e.actor, catalog.CustomerInput{Name: "Acme Bakery"})
	e.must(err)
	e.shop, err = e.cat.CreateProject(e.ctx, e.org.ID, e.actor, catalog.ProjectInput{Name: "Webshop rebuild", CustomerID: &e.cust.ID})
	e.must(err)
	e.backend, err = e.cat.CreateProject(e.ctx, e.org.ID, e.actor, catalog.ProjectInput{Name: "Administration"})
	e.must(err)

	in := func(p catalog.Project, date string) string {
		return `"project_id":` + q(p.ID) + `,"work_date":` + q(date)
	}
	e.newTime(in(e.shop, "2026-12-02") + `,"duration_minutes":240`)
	e.newTime(in(e.shop, "2026-12-04") + `,"duration_minutes":210`)
	e.newTime(in(e.backend, "2026-12-07") + `,"duration_minutes":150`)
	e.newMileage(in(e.shop, "2026-12-02") + `,"distance_meters":64000`)
	e.newMileage(in(e.backend, "2026-12-09") + `,"distance_meters":64000`)
	deleted := e.newTime(in(e.shop, "2026-12-10"))
	_, err = e.svc.DeleteTime(e.ctx, e.org.ID, deleted.ID, e.actor, 1)
	e.must(err)
	e.newTime(in(e.shop, "2026-12-03") + `,"duration_minutes":480,"user_id":` + q(e.bob))
	return e
}

// processed adds the billable hour of the second expectation.
func (e *workedExample) processed() {
	e.t.Helper()
	got := e.newTime(`"project_id":` + q(e.shop.ID) + `,"work_date":"2026-12-03","duration_minutes":60`)
	e.exec("UPDATE time_entries SET processed_at = ?, processed_by = ? WHERE id = ?", stampNow, e.alice, got.ID)
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (e *workedExample) shopRefs() string {
	return fmt.Sprintf(`"project":{"id":%q,"name":"Webshop rebuild","archived":false},"customer":{"id":%q,"name":"Acme Bakery","archived":false}`,
		e.shop.ID, e.cust.ID)
}

func (e *workedExample) backendRefs() string {
	return fmt.Sprintf(`"project":{"id":%q,"name":"Administration","archived":false},"customer":null`, e.backend.ID)
}

func TestSummaryWorkedExample(t *testing.T) {
	e := newWorkedExample(t)
	december := SummaryParams{DateFrom: "2026-12-01", DateTo: "2026-12-31", UserID: e.alice}
	want := func(timeSums, shop string) string {
		return fmt.Sprintf(`{"date_from":"2026-12-01","date_to":"2026-12-31","user_id":%q,"time":{%s},`+
			`"mileage":{"total_meters":128000,"billable_meters":64000,"non_billable_meters":64000,"processed_meters":0,"unprocessed_meters":64000},`+
			`"by_project":[{%s,%s,"mileage_meters":64000,"billable_meters":64000},`+
			`{%s,"time_minutes":150,"billable_minutes":0,"mileage_meters":64000,"billable_meters":0}]}`,
			e.alice, timeSums, e.shopRefs(), shop, e.backendRefs())
	}

	got, err := e.svc.Summary(e.ctx, e.org.ID, Access{}, december)
	e.must(err)
	first := want(`"total_minutes":600,"billable_minutes":450,"non_billable_minutes":150,"processed_minutes":0,"unprocessed_minutes":450`,
		`"time_minutes":450,"billable_minutes":450`)
	if s := asJSON(t, got); s != first {
		t.Errorf("got  %s\nwant %s", s, first)
	}

	e.processed()
	got, err = e.svc.Summary(e.ctx, e.org.ID, Access{}, december)
	e.must(err)
	second := want(`"total_minutes":660,"billable_minutes":510,"non_billable_minutes":150,"processed_minutes":60,"unprocessed_minutes":450`,
		`"time_minutes":510,"billable_minutes":510`)
	if s := asJSON(t, got); s != second {
		t.Errorf("got  %s\nwant %s", s, second)
	}

	// The totals are those of the entry list with the same filter.
	for _, userID := range []string{"", e.alice, e.bob, ids.New()} {
		got, err := e.svc.Summary(e.ctx, e.org.ID, Access{}, SummaryParams{DateFrom: "2026-12-01", DateTo: "2026-12-31", UserID: userID})
		e.must(err)
		page, err := e.svc.List(e.ctx, e.org.ID, Access{}, ListParams{Filter: Filter{DateFrom: "2026-12-01", DateTo: "2026-12-31", UserID: userID}, Limit: 1})
		e.must(err)
		if got.Time.TotalMinutes != page.Totals.TimeMinutes || got.Mileage.TotalMeters != page.Totals.MileageMeters {
			t.Errorf("user %q: %+v %+v, list %+v", userID, got.Time, got.Mileage, page.Totals)
		}
		if (got.UserID == nil) != (userID == "") {
			t.Errorf("user %q: user_id %v", userID, got.UserID)
		}
	}

	// Only dates within the period count, and an empty period has an empty list.
	empty, err := e.svc.Summary(e.ctx, e.org.ID, Access{}, SummaryParams{DateFrom: "2027-02-01", DateTo: "2027-02-01"})
	e.must(err)
	if empty.ByProject == nil || len(empty.ByProject) != 0 || empty.Time.TotalMinutes != 0 {
		t.Errorf("%+v", empty)
	}
	other, err := e.svc.Summary(e.ctx, e.other.ID, Access{}, SummaryParams{DateFrom: "2026-12-01", DateTo: "2026-12-31"})
	e.must(err)
	if len(other.ByProject) != 0 {
		t.Errorf("another organization: %+v", other)
	}
}

func TestSummaryOrdersByCustomerThenProject(t *testing.T) {
	e := newWorkedExample(t)
	zeta, err := e.cat.CreateCustomer(e.ctx, e.org.ID, e.actor, catalog.CustomerInput{Name: "zeta example"})
	e.must(err)
	for _, in := range []catalog.ProjectInput{{Name: "b internal"}, {Name: "Alpha", CustomerID: &zeta.ID}, {Name: "annual care", CustomerID: &e.cust.ID}} {
		p, err := e.cat.CreateProject(e.ctx, e.org.ID, e.actor, in)
		e.must(err)
		e.newTime(`"project_id":` + q(p.ID) + `,"work_date":"2026-12-15"`)
	}
	got, err := e.svc.Summary(e.ctx, e.org.ID, Access{}, SummaryParams{DateFrom: "2026-12-01", DateTo: "2026-12-31"})
	e.must(err)
	var names []string
	for _, p := range got.ByProject {
		names = append(names, p.Project.Name)
	}
	if s := fmt.Sprint(names); s != "[annual care Webshop rebuild Alpha Administration b internal]" {
		t.Error(s)
	}
}

func TestSummaryAccessAndPeriod(t *testing.T) {
	e := newWorkedExample(t)
	own := Access{OwnerID: e.alice}
	got, err := e.svc.Summary(e.ctx, e.org.ID, own, SummaryParams{DateFrom: "2026-12-01", DateTo: "2026-12-31"})
	e.must(err)
	if got.UserID == nil || *got.UserID != e.alice || got.Time.TotalMinutes != 600 {
		t.Errorf("own %+v", got)
	}
	_, err = e.svc.Summary(e.ctx, e.org.ID, own, SummaryParams{DateFrom: "2026-12-01", DateTo: "2026-12-31", UserID: e.bob})
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("another user: %v", err)
	}
	for _, tc := range []struct{ from, to, field, code string }{
		{"", "2026-12-31", "date_from", "required"},
		{"2026-12-01", "", "date_to", "required"},
		{"1999-12-31", "2000-01-01", "date_from", "invalid"},
		{"2026-12-01", "2026-12-32", "date_to", "invalid"},
		{"2026-12-02", "2026-12-01", "date_to", "before_start"},
		{"2026-01-01", "2027-01-02", "date_to", "range"},
		{"2028-01-01", "2029-01-01", "date_to", "range"},
	} {
		_, err := e.svc.Summary(e.ctx, e.org.ID, Access{}, SummaryParams{DateFrom: tc.from, DateTo: tc.to})
		wantField(t, err, tc.field, tc.code)
	}
	for _, period := range [][2]string{{"2026-01-01", "2027-01-01"}, {"2028-01-01", "2028-12-31"}, {"2026-12-01", "2026-12-01"}} {
		_, err := e.svc.Summary(e.ctx, e.org.ID, Access{}, SummaryParams{DateFrom: period[0], DateTo: period[1]})
		e.must(err)
	}
}

func TestOutstanding(t *testing.T) {
	e := newWorkedExample(t)
	want := func(userID string) string {
		return fmt.Sprintf(`{"user_id":%q,"time_minutes":450,"mileage_meters":64000,"oldest_work_date":"2026-12-02",`+
			`"by_project":[{%s,"time_minutes":450,"mileage_meters":64000,"oldest_work_date":"2026-12-02"}]}`, userID, e.shopRefs())
	}
	got, err := e.svc.Outstanding(e.ctx, e.org.ID, Access{}, e.alice)
	e.must(err)
	if s := asJSON(t, got); s != want(e.alice) {
		t.Errorf("got  %s\nwant %s", s, want(e.alice))
	}

	// Processed work is no longer outstanding.
	e.processed()
	got, err = e.svc.Outstanding(e.ctx, e.org.ID, Access{OwnerID: e.alice}, "")
	e.must(err)
	if s := asJSON(t, got); s != want(e.alice) {
		t.Errorf("after processing: %s", s)
	}
	if _, err := e.svc.Outstanding(e.ctx, e.org.ID, Access{OwnerID: e.alice}, e.bob); !errors.Is(err, ErrForbidden) {
		t.Errorf("another user: %v", err)
	}

	// All dates count, and the totals are those of the unprocessed list.
	e.newTime(`"project_id":` + q(e.shop.ID) + `,"work_date":"2025-03-01"`)
	all, err := e.svc.Outstanding(e.ctx, e.org.ID, Access{}, "")
	e.must(err)
	page, err := e.svc.List(e.ctx, e.org.ID, Access{}, ListParams{Filter: Filter{State: StateUnprocessed}, Limit: 1})
	e.must(err)
	if all.UserID != nil || all.TimeMinutes != page.Totals.TimeMinutes || all.MileageMeters != page.Totals.MileageMeters ||
		all.TimeMinutes != 990 || all.OldestWorkDate == nil || *all.OldestWorkDate != "2025-03-01" {
		t.Errorf("%s, list %+v", asJSON(t, all), page.Totals)
	}

	none, err := e.svc.Outstanding(e.ctx, e.org.ID, Access{}, ids.New())
	e.must(err)
	if none.OldestWorkDate != nil || none.ByProject == nil || len(none.ByProject) != 0 {
		t.Errorf("%s", asJSON(t, none))
	}
}
