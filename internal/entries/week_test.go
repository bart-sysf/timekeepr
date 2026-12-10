package entries

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/bart-sysf/timekeepr/internal/catalog"
)

// weekWorld is the worked example: two customers with a project each.
type weekWorld struct {
	*env
	acme, harbor catalog.Customer
	shop, portal catalog.Project
}

func newWeekWorld(t *testing.T) *weekWorld {
	t.Helper()
	w := &weekWorld{env: newEnv(t)}
	var err error
	w.acme, err = w.cat.CreateCustomer(w.ctx, w.org.ID, w.actor, catalog.CustomerInput{Name: "Acme Bakery"})
	w.must(err)
	w.harbor, err = w.cat.CreateCustomer(w.ctx, w.org.ID, w.actor, catalog.CustomerInput{Name: "Harbor Clinic"})
	w.must(err)
	w.shop, err = w.cat.CreateProject(w.ctx, w.org.ID, w.actor, catalog.ProjectInput{Name: "Webshop rebuild", CustomerID: &w.acme.ID})
	w.must(err)
	w.portal, err = w.cat.CreateProject(w.ctx, w.org.ID, w.actor, catalog.ProjectInput{Name: "Intake portal", CustomerID: &w.harbor.ID})
	w.must(err)
	return w
}

func (w *weekWorld) time(project, workType, date string, minutes int, text string) TimeEntry {
	w.t.Helper()
	return w.newTime(fmt.Sprintf(`"project_id":%q,"work_type_id":%q,"work_date":%q,"duration_minutes":%d,"description":%q`,
		project, workType, date, minutes, text))
}

func (w *weekWorld) trip(project, date, origin, destination string, back bool, meters int, purpose string) MileageEntry {
	w.t.Helper()
	return w.newMileage(fmt.Sprintf(`"project_id":%q,"work_date":%q,"origin":%q,"destination":%q,"return_trip":%t,"distance_meters":%d,"purpose":%q`,
		project, date, origin, destination, back, meters, purpose))
}

func (w *weekWorld) week(user, start string) Week {
	w.t.Helper()
	out, err := w.svc.Week(w.ctx, w.org, Access{}, user, start)
	w.must(err)
	return out
}

func (w *weekWorld) example() {
	w.t.Helper()
	w.time(w.portal.ID, w.dev.ID, "2026-12-02", 60, "Intake forms")
	w.time(w.shop.ID, w.dev.ID, "2026-12-03", 60, "Product import")
	w.trip(w.shop.ID, "2026-12-01", "Office", "Acme Bakery", true, 64000, "Planning meeting")

	w.time(w.shop.ID, w.dev.ID, "2026-12-07", 360, "Checkout flow")
	w.time(w.shop.ID, w.dev.ID, "2026-12-08", 450, "Checkout flow")
	w.time(w.shop.ID, w.dev.ID, "2026-12-09", 180, "Checkout flow")
	w.time(w.shop.ID, w.dev.ID, "2026-12-09", 120, "Product import")
	w.time(w.shop.ID, w.meet.ID, "2026-12-07", 60, "Sprint review")
	gone := w.time(w.shop.ID, w.meet.ID, "2026-12-10", 120, "Cancelled")
	_, err := w.svc.DeleteTime(w.ctx, w.org.ID, gone.ID, w.actor, gone.Version)
	w.must(err)
	w.trip(w.shop.ID, "2026-12-07", "Office", "Acme Bakery", true, 64000, "Planning meeting")
	w.trip(w.shop.ID, "2026-12-09", "Office", "Acme Bakery", true, 64000, "Delivery")
	w.newTime(fmt.Sprintf(`"user_id":%q,"project_id":%q,"work_date":"2026-12-07","duration_minutes":480`, w.bob, w.shop.ID))
}

func minutes(cells [7][]TimeEntry) (out [7][]int64) {
	for i, c := range cells {
		for _, e := range c {
			out[i] = append(out[i], e.DurationMinutes)
		}
	}
	return out
}

func same(t *testing.T, name string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %#v, want %#v", name, got, want)
	}
}

func TestWeekWorkedExample(t *testing.T) {
	w := newWeekWorld(t)
	w.example()
	w.clock = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	out := w.week(w.alice, "2026-12-07")

	same(t, "range", []string{out.Start, out.End, out.Today}, []string{"2026-12-07", "2026-12-13", "2026-12-10"})
	same(t, "days", out.Days, [7]string{"2026-12-07", "2026-12-08", "2026-12-09", "2026-12-10", "2026-12-11", "2026-12-12", "2026-12-13"})
	same(t, "user", out.User, WeekUser{ID: w.alice, DisplayName: "Alice Example"})

	if len(out.TimeRows) != 2 {
		t.Fatalf("time rows: %d", len(out.TimeRows))
	}
	dev, meet := out.TimeRows[0], out.TimeRows[1]
	same(t, "dev key", []string{dev.Project.Name, dev.Customer.Name, dev.WorkType.Name}, []string{"Webshop rebuild", "Acme Bakery", "Development"})
	same(t, "dev cells", minutes(dev.Cells), [7][]int64{{360}, {450}, {180, 120}})
	same(t, "dev total", dev.TotalMinutes, int64(1110))
	same(t, "dev texts", dev.Descriptions, []string{"Product import", "Checkout flow"})
	same(t, "meet", []any{meet.WorkType.Name, meet.TotalMinutes, meet.Descriptions}, []any{"Meetings", int64(60), []string{"Sprint review"}})

	if len(out.MileageRows) != 1 {
		t.Fatalf("mileage rows: %d", len(out.MileageRows))
	}
	m := out.MileageRows[0]
	same(t, "mileage", []any{m.Origin, m.Destination, m.ReturnTrip, m.TotalMeters, m.Descriptions},
		[]any{"Office", "Acme Bakery", true, int64(128000), []string{"Delivery", "Planning meeting"}})

	same(t, "totals", []int64{out.Totals.TimeMinutes, out.Totals.MileageMeters}, []int64{1170, 128000})
	same(t, "monday", out.Totals.Days[0], WeekDayTotal{Date: "2026-12-07", TimeMinutes: 420, MileageMeters: 64000})
	same(t, "wednesday", out.Totals.Days[2], WeekDayTotal{Date: "2026-12-09", TimeMinutes: 300, MileageMeters: 64000})

	list, err := w.svc.totals(w.ctx, w.org.ID, Filter{UserID: w.alice, DateFrom: "2026-12-07", DateTo: "2026-12-13"})
	w.must(err)
	same(t, "list totals", []int64{out.Totals.TimeMinutes, out.Totals.MileageMeters}, []int64{list.TimeMinutes, list.MileageMeters})

	if len(out.PreviousRows.Time) != 1 || len(out.PreviousRows.Mileage) != 0 {
		t.Fatalf("previous: %+v", out.PreviousRows)
	}
	p := out.PreviousRows.Time[0]
	same(t, "previous", []any{p.Project.Name, p.WorkType.Name, p.Descriptions}, []any{"Intake portal", "Development", []string{"Intake forms"}})

	raw, err := json.Marshal(out)
	w.must(err)
	for _, key := range []string{`"time_rows":[`, `"mileage_rows":[`, `"previous_rows":{"time":[`, `"mileage":[]`, `"total_minutes":1110`, `"total_meters":128000`, `"display_name":"Alice Example","disabled":false`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("json lacks %s", key)
		}
	}
	for _, bad := range []string{`"descriptions":null`, `"cells":[null`, `,null,`} {
		if strings.Contains(string(raw), bad) {
			t.Errorf("a slice encodes as null (%s): %s", bad, raw)
		}
	}
}

func TestWeekEmptyEncodesArrays(t *testing.T) {
	w := newWeekWorld(t)
	raw, err := json.Marshal(w.week(w.alice, "2026-12-07"))
	w.must(err)
	for _, key := range []string{`"time_rows":[]`, `"mileage_rows":[]`, `"previous_rows":{"time":[],"mileage":[]}`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("json lacks %s: %s", key, raw)
		}
	}
}

func TestWeekStart(t *testing.T) {
	for date, want := range map[string]string{"2026-12-07": "2026-12-07", "2026-12-10": "2026-12-07", "2026-12-13": "2026-12-07", "2027-01-03": "2026-12-28"} {
		got, ok := WeekStart(date)
		if !ok || got != want {
			t.Errorf("WeekStart(%s) = %s %t, want %s", date, got, ok, want)
		}
	}
	if _, ok := WeekStart("soon"); ok {
		t.Error("WeekStart accepted text")
	}

	w := newWeekWorld(t)
	// Sunday 23:30 UTC is already Monday in Amsterdam.
	w.clock = time.Date(2026, 12, 13, 23, 30, 0, 0, time.UTC)
	same(t, "default start", w.week(w.alice, "").Start, "2026-12-14")
	for _, start := range []string{"2000-01-03", "2099-12-21"} {
		same(t, start, w.week(w.alice, start).Start, start)
	}
	for _, start := range []string{"2026-12-08", "1999-12-27", "2099-12-28", "2026-12-7", "soon"} {
		if _, err := w.svc.Week(w.ctx, w.org, Access{}, w.alice, start); !errors.Is(err, ErrBadWeek) {
			t.Errorf("%s: %v", start, err)
		}
	}
}

func TestWeekMembers(t *testing.T) {
	w := newWeekWorld(t)
	same(t, "disabled", w.week(w.off, "2026-12-07").User.Disabled, true)
	for _, user := range []string{w.gone, w.foreign} {
		if _, err := w.svc.Week(w.ctx, w.org, Access{}, user, "2026-12-07"); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", user, err)
		}
	}
}

func TestWeekDescriptionsAreDistinctRecentAndLimited(t *testing.T) {
	w := newWeekWorld(t)
	w.time(w.shop.ID, w.dev.ID, "2026-11-29", 15, "Too old")
	w.time(w.shop.ID, w.dev.ID, "2026-11-30", 15, "Text 1")
	for i := 2; i <= 12; i++ {
		w.time(w.shop.ID, w.dev.ID, "2026-12-07", 15, fmt.Sprintf("Text %d", i))
	}
	w.time(w.shop.ID, w.dev.ID, "2026-12-07", 15, "Text 5")
	got := w.week(w.alice, "2026-12-07").TimeRows[0].Descriptions
	same(t, "texts", got, []string{"Text 5", "Text 12", "Text 11", "Text 10", "Text 9", "Text 8", "Text 7", "Text 6", "Text 4", "Text 3"})
}

func TestWeekRowOrderAndKeys(t *testing.T) {
	w := newWeekWorld(t)
	lower, err := w.cat.CreateCustomer(w.ctx, w.org.ID, w.actor, catalog.CustomerInput{Name: "beta"})
	w.must(err)
	beta, err := w.cat.CreateProject(w.ctx, w.org.ID, w.actor, catalog.ProjectInput{Name: "Zeta", CustomerID: &lower.ID})
	w.must(err)
	for _, p := range []string{w.admin.ID, w.portal.ID, beta.ID, w.shop.ID} {
		w.time(p, w.meet.ID, "2026-12-07", 15, "x")
		w.time(p, w.dev.ID, "2026-12-07", 15, "x")
	}
	w.trip(w.admin.ID, "2026-12-07", "Office", "A", false, 1000, "x")
	w.trip(w.shop.ID, "2026-12-07", "office", "A", false, 1000, "x")
	w.trip(w.shop.ID, "2026-12-07", "Office", "B", false, 1000, "x")
	w.trip(w.shop.ID, "2026-12-07", "Office", "A", true, 1000, "x")
	w.trip(w.shop.ID, "2026-12-07", "Office", "A", false, 1000, "x")
	out := w.week(w.alice, "2026-12-07")

	var got []string
	for _, r := range out.TimeRows {
		got = append(got, r.Project.Name+"/"+r.WorkType.Name)
	}
	same(t, "time order", got, []string{"Webshop rebuild/Development", "Webshop rebuild/Meetings", "Zeta/Development", "Zeta/Meetings",
		"Intake portal/Development", "Intake portal/Meetings", "Internal administration/Development", "Internal administration/Meetings"})
	got = nil
	for _, r := range out.MileageRows {
		got = append(got, fmt.Sprintf("%s>%s %t", r.Origin, r.Destination, r.ReturnTrip))
	}
	same(t, "mileage order", got, []string{"Office>A false", "Office>A true", "Office>B false", "office>A false", "Office>A false"})
	if out.MileageRows[4].Customer != nil {
		t.Error("the internal row has a customer")
	}
}

func TestWeekArchivedReferences(t *testing.T) {
	w := newWeekWorld(t)
	w.time(w.portal.ID, w.dev.ID, "2026-12-01", 60, "Archived project")
	w.time(w.shop.ID, w.meet.ID, "2026-12-01", 60, "Archived work type")
	w.trip(w.portal.ID, "2026-12-01", "Office", "A", false, 1000, "Archived project")
	w.trip(w.shop.ID, "2026-12-01", "Office", "B", false, 1000, "Kept")
	w.time(w.portal.ID, w.meet.ID, "2026-12-07", 60, "Current")
	w.exec("UPDATE projects SET archived_at = ? WHERE id = ?", stampNow, w.portal.ID)
	w.exec("UPDATE work_types SET archived_at = ? WHERE id = ?", stampNow, w.meet.ID)
	out := w.week(w.alice, "2026-12-07")

	if len(out.TimeRows) != 1 || !out.TimeRows[0].Project.Archived || !out.TimeRows[0].WorkType.Archived {
		t.Fatalf("current rows: %+v", out.TimeRows)
	}
	same(t, "previous time", len(out.PreviousRows.Time), 0)
	if len(out.PreviousRows.Mileage) != 1 || out.PreviousRows.Mileage[0].Destination != "B" {
		t.Fatalf("previous mileage: %+v", out.PreviousRows.Mileage)
	}
	same(t, "previous texts", out.PreviousRows.Mileage[0].Descriptions, []string{"Kept"})
}
