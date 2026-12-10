package entries

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

// reportExample is the synthetic first quarter of 2026 of the report rules.
// Bob left and Old Mill Foods was archived after their entries were made.
type reportExample struct {
	*env
	acme, mill            catalog.Customer
	shop, legacy, office  catalog.Project
	trip5, trip6, trip7   string
	theirProject, theirID string
}

func newReportExample(t *testing.T) *reportExample {
	t.Helper()
	e := &reportExample{env: newEnv(t)}
	var err error
	customer := func(name string) catalog.Customer {
		c, err := e.cat.CreateCustomer(e.ctx, e.org.ID, e.actor, catalog.CustomerInput{Name: name})
		e.must(err)
		return c
	}
	project := func(name string, customerID *string) catalog.Project {
		p, err := e.cat.CreateProject(e.ctx, e.org.ID, e.actor, catalog.ProjectInput{Name: name, CustomerID: customerID})
		e.must(err)
		return p
	}
	e.acme, e.mill = customer("Acme Bakery"), customer("Old Mill Foods")
	e.shop, e.legacy, e.office = project("Webshop rebuild", &e.acme.ID), project("Legacy site", &e.mill.ID), project("Administration", nil)

	body := func(user string, p catalog.Project, date string) string {
		return `"user_id":` + q(user) + `,"project_id":` + q(p.ID) + `,"work_date":` + q(date)
	}
	work := func(user string, p catalog.Project, date string, w catalog.WorkType, minutes int) TimeEntry {
		return e.newTime(body(user, p, date) + fmt.Sprintf(`,"work_type_id":%q,"duration_minutes":%d`, w.ID, minutes))
	}
	trip := func(user string, p catalog.Project, date, extra string) MileageEntry {
		return e.newMileage(body(user, p, date) + "," + extra)
	}
	processed := func(table, id string) {
		e.exec("UPDATE "+table+" SET processed_at = ?, processed_by = ? WHERE id = ?", stampNow, e.alice, id)
	}

	one := work(e.alice, e.shop, "2026-01-12", e.dev, 240)
	processed("time_entries", one.ID)
	work(e.alice, e.office, "2026-01-20", e.meet, 60)
	work(e.bob, e.legacy, "2026-02-03", e.dev, 120)
	work(e.alice, e.shop, "2026-02-10", e.meet, 90)
	e.trip5 = trip(e.alice, e.shop, "2026-01-12", `"distance_meters":64000,"destination":"Acme Bakery","return_trip":true,"purpose":"Sprint review"`).ID
	processed("mileage_entries", e.trip5)
	e.trip6 = trip(e.alice, e.office, "2026-02-17", `"distance_meters":12500,"destination":"Post office","purpose":"Mail"`).ID
	e.trip7 = trip(e.bob, e.legacy, "2026-02-03", `"distance_meters":30250,"destination":"Old Mill","purpose":"Data migration"`).ID
	gone := work(e.alice, e.shop, "2026-02-11", e.dev, 30)
	_, err = e.svc.DeleteTime(e.ctx, e.org.ID, gone.ID, e.actor, 1)
	e.must(err)
	goneTrip := trip(e.alice, e.shop, "2026-03-02", `"distance_meters":1000`)
	_, err = e.svc.DeleteMileage(e.ctx, e.org.ID, goneTrip.ID, e.actor, 1)
	e.must(err)

	theirs, err := e.cat.CreateProject(e.ctx, e.other.ID, e.actor, catalog.ProjectInput{Name: "Sample project"})
	e.must(err)
	theirType, err := e.cat.CreateWorkType(e.ctx, e.other.ID, e.actor, catalog.WorkTypeInput{Name: "Development"})
	e.must(err)
	their, _, err := e.svc.CreateTime(e.ctx, e.other, e.actor, merged[TimeFields](t, map[string]any{"project_id": theirs.ID,
		"work_type_id": theirType.ID, "work_date": "2026-01-12", "duration_minutes": 120, "description": "Work"}, ""), nil)
	e.must(err)
	e.theirProject, e.theirID = theirs.ID, their.ID
	work(e.alice, e.shop, "2025-12-31", e.dev, 45)

	e.legacy, err = e.cat.ArchiveProject(e.ctx, e.org.ID, e.legacy.ID, e.actor, e.legacy.Version)
	e.must(err)
	e.mill, err = e.cat.ArchiveCustomer(e.ctx, e.org.ID, e.mill.ID, e.actor, e.mill.Version, false)
	e.must(err)
	e.exec("UPDATE organization_memberships SET removed_at = ? WHERE organization_id = ? AND user_id = ?", stampNow, e.org.ID, e.bob)
	return e
}

func quarter(groupBy string) BreakdownParams {
	return BreakdownParams{Filter: Filter{DateFrom: "2026-01-01", DateTo: "2026-03-31"}, GroupBy: groupBy}
}

func (e *reportExample) breakdown(p BreakdownParams) Breakdown {
	e.t.Helper()
	got, err := e.svc.Breakdown(e.ctx, e.org.ID, Access{}, p)
	e.must(err)
	return got
}

func timeJSON(total, billable, non, processed, unprocessed int) string {
	return fmt.Sprintf(`{"total_minutes":%d,"billable_minutes":%d,"non_billable_minutes":%d,"processed_minutes":%d,"unprocessed_minutes":%d}`,
		total, billable, non, processed, unprocessed)
}

func mileageJSON(total, billable, non, processed, unprocessed int) string {
	return fmt.Sprintf(`{"total_meters":%d,"billable_meters":%d,"non_billable_meters":%d,"processed_meters":%d,"unprocessed_meters":%d}`,
		total, billable, non, processed, unprocessed)
}

func groupJSON(key, name string, archived bool, customer, times, mileage, bp string) string {
	return fmt.Sprintf(`{"key":%q,"name":%q,"archived":%t,"customer":%s,"time":%s,"mileage":%s,"utilization_bp":%s}`,
		key, name, archived, customer, times, mileage, bp)
}

func TestReportsWorkedExample(t *testing.T) {
	e := newReportExample(t)
	var (
		noTime    = timeJSON(0, 0, 0, 0, 0)
		noMileage = mileageJSON(0, 0, 0, 0, 0)
		acmeKM    = mileageJSON(64000, 64000, 0, 64000, 0)
		millKM    = mileageJSON(30250, 30250, 0, 0, 30250)
		officeKM  = mileageJSON(12500, 0, 12500, 0, 0)
		allKM     = mileageJSON(106750, 94250, 12500, 64000, 30250)
		allTime   = timeJSON(510, 450, 60, 240, 210)
		acmeTime  = timeJSON(330, 330, 0, 240, 90)
		millTime  = timeJSON(120, 120, 0, 0, 120)
		offTime   = timeJSON(60, 0, 60, 0, 0)
		ref       = func(c catalog.Customer, archived bool) string {
			return fmt.Sprintf(`{"id":%q,"name":%q,"archived":%t}`, c.ID, c.Name, archived)
		}
	)
	for _, tc := range []struct {
		groupBy, totalsKM, bp string
		excluded              bool
		groups                []string
	}{
		{GroupMonth, allKM, "8824", false, []string{
			groupJSON("2026-01", "2026-01", false, "null", timeJSON(300, 240, 60, 240, 0), acmeKM, "8000"),
			groupJSON("2026-02", "2026-02", false, "null", timeJSON(210, 210, 0, 0, 210), mileageJSON(42750, 30250, 12500, 0, 30250), "10000"),
			groupJSON("2026-03", "2026-03", false, "null", noTime, noMileage, "null"),
		}},
		{GroupCustomer, allKM, "8824", false, []string{
			groupJSON(e.acme.ID, "Acme Bakery", false, "null", acmeTime, acmeKM, "10000"),
			groupJSON(e.mill.ID, "Old Mill Foods", true, "null", millTime, millKM, "10000"),
			groupJSON("none", "", false, "null", offTime, officeKM, "0"),
		}},
		{GroupProject, allKM, "8824", false, []string{
			groupJSON(e.shop.ID, "Webshop rebuild", false, ref(e.acme, false), acmeTime, acmeKM, "10000"),
			groupJSON(e.legacy.ID, "Legacy site", true, ref(e.mill, true), millTime, millKM, "10000"),
			groupJSON(e.office.ID, "Administration", false, "null", offTime, officeKM, "0"),
		}},
		{GroupWorkType, noMileage, "8824", true, []string{
			groupJSON(e.dev.ID, "Development", false, "null", timeJSON(360, 360, 0, 240, 120), noMileage, "10000"),
			groupJSON(e.meet.ID, "Meetings", false, "null", timeJSON(150, 90, 60, 0, 90), noMileage, "6000"),
		}},
		{GroupUser, allKM, "8824", false, []string{
			groupJSON(e.alice, "Alice Example", false, "null", timeJSON(390, 330, 60, 240, 90), mileageJSON(76500, 64000, 12500, 64000, 0), "8462"),
			groupJSON(e.bob, "Bob Example", true, "null", millTime, millKM, "10000"),
		}},
	} {
		want := fmt.Sprintf(`{"date_from":"2026-01-01","date_to":"2026-03-31","user_id":null,"group_by":%q,"mileage_excluded":%t,`+
			`"totals":{"time":%s,"mileage":%s,"utilization_bp":%s},"groups":[%s]}`,
			tc.groupBy, tc.excluded, allTime, tc.totalsKM, tc.bp, strings.Join(tc.groups, ","))
		got := e.breakdown(quarter(tc.groupBy))
		if s := asJSON(t, got); s != want {
			t.Errorf("%s:\ngot  %s\nwant %s", tc.groupBy, s, want)
		}
	}

	unprocessed := quarter(GroupCustomer)
	unprocessed.State = StateUnprocessed
	got := e.breakdown(unprocessed)
	if got.Totals.Time.TotalMinutes != 210 || got.Totals.Mileage.TotalMeters != 30250 || len(got.Groups) != 2 ||
		got.Groups[0].Name != "Acme Bakery" || got.Groups[0].Time.TotalMinutes != 90 || got.Groups[0].Mileage.TotalMeters != 0 ||
		got.Groups[1].Name != "Old Mill Foods" || got.Groups[1].Time.TotalMinutes != 120 || got.Groups[1].Mileage.TotalMeters != 30250 {
		t.Errorf("unprocessed: %s", asJSON(t, got))
	}

	var buf bytes.Buffer
	e.must(e.svc.WriteBreakdownCSV(e.ctx, &buf, e.breakdown(quarter(GroupCustomer))))
	want := "\ufeff" + strings.Join([]string{
		"row_type,group_by,key,name,archived,customer,time_minutes,billable_minutes,non_billable_minutes,processed_minutes,unprocessed_minutes,distance_meters,distance_km,billable_meters,non_billable_meters,processed_meters,unprocessed_meters,utilization_percent",
		"group,customer," + e.acme.ID + ",Acme Bakery,false,,330,330,0,240,90,64000,64,64000,0,64000,0,100.00",
		"group,customer," + e.mill.ID + ",Old Mill Foods,true,,120,120,0,0,120,30250,30.25,30250,0,0,30250,100.00",
		"group,customer,none,,false,,60,0,60,0,0,12500,12.5,0,12500,0,0,0.00",
		"total,customer,,,,,510,450,60,240,210,106750,106.75,94250,12500,64000,30250,88.24",
		"",
	}, "\r\n")
	if buf.String() != want {
		t.Errorf("breakdown csv:\ngot  %q\nwant %q", buf.String(), want)
	}
	buf.Reset()
	e.must(e.svc.WriteBreakdownCSV(e.ctx, &buf, e.breakdown(quarter(GroupProject))))
	if !strings.Contains(buf.String(), "group,project,"+e.legacy.ID+",Legacy site,true,Old Mill Foods,120,") ||
		!strings.Contains(buf.String(), "group,project,"+e.office.ID+",Administration,false,,60,") {
		t.Errorf("project csv: %q", buf.String())
	}
	buf.Reset()
	e.must(e.svc.WriteBreakdownCSV(e.ctx, &buf, e.breakdown(quarter(GroupMonth))))
	if !strings.Contains(buf.String(), "group,month,2026-03,2026-03,false,,0,0,0,0,0,0,0,0,0,0,0,\r\n") {
		t.Errorf("month csv: %q", buf.String())
	}

	// The trip log of one member, and of everyone.
	period := SummaryParams{DateFrom: "2026-01-01", DateTo: "2026-03-31", UserID: e.alice}
	log, err := e.svc.TripLog(e.ctx, e.org.ID, Access{}, period)
	e.must(err)
	alice := fmt.Sprintf(`"user":{"id":%q,"display_name":"Alice Example"}`, e.alice)
	wantLog := fmt.Sprintf(`{"date_from":"2026-01-01","date_to":"2026-03-31","user_id":%q,"trip_count":2,"total_meters":76500,`+
		`"months":[{"month":"2026-01","trip_count":1,"total_meters":64000},{"month":"2026-02","trip_count":1,"total_meters":12500},{"month":"2026-03","trip_count":0,"total_meters":0}],`+
		`"trips":[{"id":%q,"work_date":"2026-01-12",%s,"origin":"Office","destination":"Acme Bakery","return_trip":true,"purpose":"Sprint review","distance_meters":64000,`+
		`"project":{"id":%q,"name":"Webshop rebuild","archived":false},"customer":{"id":%q,"name":"Acme Bakery","archived":false},"billable":true,"state":"processed"},`+
		`{"id":%q,"work_date":"2026-02-17",%s,"origin":"Office","destination":"Post office","return_trip":false,"purpose":"Mail","distance_meters":12500,`+
		`"project":{"id":%q,"name":"Administration","archived":false},"customer":null,"billable":false,"state":"non_billable"}]}`,
		e.alice, e.trip5, alice, e.shop.ID, e.acme.ID, e.trip6, alice, e.office.ID)
	if s := asJSON(t, log); s != wantLog {
		t.Errorf("trip log:\ngot  %s\nwant %s", s, wantLog)
	}
	buf.Reset()
	e.must(e.svc.WriteTripLogCSV(e.ctx, &buf, log))
	wantCSV := "\ufeff" + strings.Join([]string{
		"row_type,month,work_date,user,origin,destination,return_trip,purpose,distance_meters,distance_km,project,customer,billable,state,entry_id",
		"trip,2026-01,2026-01-12,Alice Example,Office,Acme Bakery,true,Sprint review,64000,64,Webshop rebuild,Acme Bakery,true,processed," + e.trip5,
		"month_total,2026-01,,,,,,,64000,64,,,,,",
		"trip,2026-02,2026-02-17,Alice Example,Office,Post office,false,Mail,12500,12.5,Administration,,false,non_billable," + e.trip6,
		"month_total,2026-02,,,,,,,12500,12.5,,,,,",
		"month_total,2026-03,,,,,,,0,0,,,,,",
		"period_total,,,,,,,,76500,76.5,,,,,",
		"",
	}, "\r\n")
	if buf.String() != wantCSV {
		t.Errorf("trip csv:\ngot  %q\nwant %q", buf.String(), wantCSV)
	}

	period.UserID = ""
	log, err = e.svc.TripLog(e.ctx, e.org.ID, Access{}, period)
	e.must(err)
	var order []string
	for _, trip := range log.Trips {
		order = append(order, trip.ID)
	}
	if fmt.Sprint(order) != fmt.Sprint([]string{e.trip5, e.trip7, e.trip6}) || log.TotalMeters != 106750 || log.TripCount != 3 ||
		log.UserID != nil || log.Months[1] != (TripMonth{Month: "2026-02", TripCount: 2, TotalMeters: 42750}) {
		t.Errorf("everyone: %s", asJSON(t, log))
	}

	// Nothing of the other organization, and nothing deleted.
	for _, v := range []any{e.breakdown(quarter(GroupProject)), log} {
		if s := asJSON(t, v); strings.Contains(s, e.theirProject) || strings.Contains(s, e.theirID) {
			t.Errorf("foreign data: %s", s)
		}
	}
}

func TestReportsReconcile(t *testing.T) {
	e := newReportExample(t)
	for _, userID := range []string{"", e.alice, e.bob} {
		summary, err := e.svc.Summary(e.ctx, e.org.ID, Access{}, SummaryParams{DateFrom: "2026-01-01", DateTo: "2026-03-31", UserID: userID})
		e.must(err)
		log, err := e.svc.TripLog(e.ctx, e.org.ID, Access{}, SummaryParams{DateFrom: "2026-01-01", DateTo: "2026-03-31", UserID: userID})
		e.must(err)
		if log.TotalMeters != summary.Mileage.TotalMeters {
			t.Errorf("user %q: trip log %d, summary %d", userID, log.TotalMeters, summary.Mileage.TotalMeters)
		}
		for _, groupBy := range []string{GroupMonth, GroupCustomer, GroupProject, GroupWorkType, GroupUser} {
			p := quarter(groupBy)
			p.UserID = userID
			got := e.breakdown(p)
			var times TimeSums
			var mileage MileageSums
			for _, g := range got.Groups {
				times.TotalMinutes += g.Time.TotalMinutes
				times.BillableMinutes += g.Time.BillableMinutes
				times.NonBillableMinutes += g.Time.NonBillableMinutes
				times.ProcessedMinutes += g.Time.ProcessedMinutes
				times.UnprocessedMinutes += g.Time.UnprocessedMinutes
				mileage.TotalMeters += g.Mileage.TotalMeters
				mileage.BillableMeters += g.Mileage.BillableMeters
				mileage.NonBillableMeters += g.Mileage.NonBillableMeters
				mileage.ProcessedMeters += g.Mileage.ProcessedMeters
				mileage.UnprocessedMeters += g.Mileage.UnprocessedMeters
			}
			if times != got.Totals.Time || mileage != got.Totals.Mileage || got.Totals.Time != summary.Time {
				t.Errorf("%s user %q: %s", groupBy, userID, asJSON(t, got))
			}
			if groupBy != GroupWorkType && got.Totals.Mileage != summary.Mileage {
				t.Errorf("%s user %q: mileage %+v, summary %+v", groupBy, userID, got.Totals.Mileage, summary.Mileage)
			}
			page, err := e.svc.List(e.ctx, e.org.ID, Access{}, ListParams{Filter: Filter{Kind: KindTime, DateFrom: p.DateFrom, DateTo: p.DateTo, UserID: userID}, Limit: 1})
			e.must(err)
			if page.Totals.TimeMinutes != got.Totals.Time.TotalMinutes {
				t.Errorf("%s user %q: list %d", groupBy, userID, page.Totals.TimeMinutes)
			}
		}
	}
	// A work type filter leaves mileage out of every grouping.
	p := quarter(GroupCustomer)
	p.WorkTypeID = e.meet.ID
	got := e.breakdown(p)
	if !got.MileageExcluded || got.Totals.Mileage != (MileageSums{}) || got.Totals.Time.TotalMinutes != 150 {
		t.Errorf("work type filter: %s", asJSON(t, got))
	}
}

func TestBreakdownOrder(t *testing.T) {
	e := newEnv(t)
	zeta, err := e.cat.CreateCustomer(e.ctx, e.org.ID, e.actor, catalog.CustomerInput{Name: "zeta example"})
	e.must(err)
	alpha, err := e.cat.CreateCustomer(e.ctx, e.org.ID, e.actor, catalog.CustomerInput{Name: "Alpha example"})
	e.must(err)
	for _, in := range []catalog.ProjectInput{{Name: "b internal"}, {Name: "Zulu", CustomerID: &alpha.ID}, {Name: "annual care", CustomerID: &zeta.ID}} {
		p, err := e.cat.CreateProject(e.ctx, e.org.ID, e.actor, in)
		e.must(err)
		e.newTime(`"project_id":` + q(p.ID))
	}
	review, err := e.cat.CreateWorkType(e.ctx, e.org.ID, e.actor, catalog.WorkTypeInput{Name: "analysis"})
	e.must(err)
	e.newTime(`"work_type_id":` + q(review.ID) + `,"user_id":` + q(e.bob))
	for groupBy, want := range map[string]string{
		GroupCustomer: "[Alpha example Example Customer zeta example ]",
		GroupProject:  "[Zulu Website maintenance annual care b internal]",
		GroupWorkType: "[analysis Development]",
		GroupUser:     "[Alice Example Bob Example]",
		GroupMonth:    "[2026-11 2026-12 2027-01]",
	} {
		got, err := e.svc.Breakdown(e.ctx, e.org.ID, Access{}, BreakdownParams{Filter: Filter{DateFrom: "2026-11-30", DateTo: "2027-01-31"}, GroupBy: groupBy})
		e.must(err)
		var names []string
		for _, g := range got.Groups {
			names = append(names, g.Name)
		}
		if s := fmt.Sprint(names); s != want {
			t.Errorf("%s: %s, want %s", groupBy, s, want)
		}
	}
	empty, err := e.svc.Breakdown(e.ctx, e.org.ID, Access{}, BreakdownParams{Filter: Filter{DateFrom: "2020-01-01", DateTo: "2020-01-31"}, GroupBy: GroupUser})
	e.must(err)
	if empty.Groups == nil || len(empty.Groups) != 0 || empty.Totals.UtilizationBP != nil {
		t.Errorf("%s", asJSON(t, empty))
	}
}

func TestUtilizationBP(t *testing.T) {
	for _, tc := range []struct {
		billable, total int64
		want            string
	}{{450, 510, "8824"}, {240, 300, "8000"}, {90, 150, "6000"}, {0, 60, "0"}, {0, 0, "null"}, {1, 3, "3333"}, {2, 3, "6667"}, {1, 20000, "1"}} {
		if got := asJSON(t, utilizationBP(tc.billable, tc.total)); got != tc.want {
			t.Errorf("%d of %d: %s, want %s", tc.billable, tc.total, got, tc.want)
		}
	}
}

func TestReportParamsAndAccess(t *testing.T) {
	e := newReportExample(t)
	own := Access{OwnerID: e.alice}
	got, err := e.svc.Breakdown(e.ctx, e.org.ID, own, quarter(GroupUser))
	e.must(err)
	if got.UserID == nil || *got.UserID != e.alice || len(got.Groups) != 1 || got.Totals.Time.TotalMinutes != 390 {
		t.Errorf("own: %s", asJSON(t, got))
	}
	log, err := e.svc.TripLog(e.ctx, e.org.ID, own, SummaryParams{DateFrom: "2026-01-01", DateTo: "2026-03-31"})
	e.must(err)
	if log.UserID == nil || *log.UserID != e.alice || log.TripCount != 2 {
		t.Errorf("own trips: %s", asJSON(t, log))
	}
	other := quarter(GroupUser)
	other.UserID = e.bob
	if _, err := e.svc.Breakdown(e.ctx, e.org.ID, own, other); !errors.Is(err, ErrForbidden) {
		t.Errorf("breakdown of another user: %v", err)
	}
	if _, err := e.svc.TripLog(e.ctx, e.org.ID, own, SummaryParams{DateFrom: "2026-01-01", DateTo: "2026-03-31", UserID: e.bob}); !errors.Is(err, ErrForbidden) {
		t.Errorf("trips of another user: %v", err)
	}
	long := quarter(GroupMonth)
	long.DateTo = "2027-01-02"
	_, err = e.svc.Breakdown(e.ctx, e.org.ID, Access{}, long)
	wantField(t, err, "date_to", "range")
	_, err = e.svc.TripLog(e.ctx, e.org.ID, Access{}, SummaryParams{DateFrom: "2026-01-01", DateTo: "2027-01-02"})
	wantField(t, err, "date_to", "range")
	_, err = e.svc.Breakdown(e.ctx, e.org.ID, Access{}, quarter("week"))
	wantField(t, err, "group_by", "invalid")
	mileage := quarter(GroupWorkType)
	mileage.Kind = KindMileage
	_, err = e.svc.Breakdown(e.ctx, e.org.ID, Access{}, mileage)
	wantField(t, err, "kind", "invalid")
}

func TestTripLogTooLarge(t *testing.T) {
	e := newEnv(t)
	e.exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
	        INSERT INTO mileage_entries (id, organization_id, user_id, project_id, work_date, distance_meters, origin, destination, return_trip, purpose, search_key,
	                                     is_billable, created_at, created_by, created_source, updated_at, updated_by, updated_source)
	        SELECT 'row-' || i, ?, ?, ?, '2027-01-15', 1, 'A', 'B', 0, 'p', 'p', 1, ?, ?, 'ui', ?, ?, 'ui' FROM n`,
		MaxExportRows+1, e.org.ID, e.alice, e.web.ID, stampNow, e.alice, stampNow, e.alice)
	period := SummaryParams{DateFrom: "2027-01-01", DateTo: "2027-01-31"}
	if _, err := e.svc.TripLog(e.ctx, e.org.ID, Access{}, period); !errors.Is(err, ErrExportTooLarge) {
		t.Fatal(err)
	}
	e.exec("DELETE FROM mileage_entries WHERE id = 'row-1'")
	got, err := e.svc.TripLog(e.ctx, e.org.ID, Access{}, period)
	e.must(err)
	if got.TripCount != MaxExportRows || len(got.Trips) != MaxExportRows {
		t.Fatal(got.TripCount)
	}
}

func TestTargets(t *testing.T) {
	e := newReportExample(t)
	set := func(userID string, minutes int64) Target {
		t.Helper()
		got, err := e.svc.SetTarget(e.ctx, e.org.ID, e.actor, userID, 2026, &minutes)
		e.must(err)
		return got
	}
	audits := func() int {
		return e.count("SELECT count(*) FROM audit_events WHERE action LIKE 'annual_hours_target.%'")
	}
	want := func(userID, name string, former bool, target, actual, remaining, progress int) string {
		return fmt.Sprintf(`{"user":{"id":%q,"display_name":%q},"former_member":%t,"year":2026,"target_minutes":%d,"actual_minutes":%d,"remaining_minutes":%d,"progress_bp":%d}`,
			userID, name, former, target, actual, remaining, progress)
	}
	none, err := e.svc.Targets(e.ctx, e.org.ID, Access{}, 2026, "")
	e.must(err)
	if s := asJSON(t, none); s != `{"year":2026,"items":[]}` {
		t.Errorf("none: %s", s)
	}

	bob := set(e.bob, 60000)
	if s := asJSON(t, bob); s != want(e.bob, "Bob Example", true, 60000, 120, 59880, 20) {
		t.Errorf("bob: %s", s)
	}
	aliceWant := want(e.alice, "Alice Example", false, 72000, 390, 71610, 54)
	if s := asJSON(t, set(e.alice, 72000)); s != aliceWant {
		t.Errorf("alice: %s", s)
	}
	all, err := e.svc.Targets(e.ctx, e.org.ID, Access{}, 2026, "")
	e.must(err)
	if s, w := asJSON(t, all), `{"year":2026,"items":[`+aliceWant+`,`+asJSON(t, bob)+`]}`; s != w {
		t.Errorf("list:\ngot  %s\nwant %s", s, w)
	}
	own, err := e.svc.Targets(e.ctx, e.org.ID, Access{OwnerID: e.alice}, 2026, "")
	e.must(err)
	if s := asJSON(t, own); s != `{"year":2026,"items":[`+aliceWant+`]}` {
		t.Errorf("own: %s", s)
	}
	if _, err := e.svc.Targets(e.ctx, e.org.ID, Access{OwnerID: e.alice}, 2026, e.bob); !errors.Is(err, ErrForbidden) {
		t.Errorf("another user: %v", err)
	}
	for _, list := range []struct {
		org  string
		year int64
	}{{e.other.ID, 2026}, {e.org.ID, 2025}} {
		got, err := e.svc.Targets(e.ctx, list.org, Access{}, list.year, "")
		e.must(err)
		if len(got.Items) != 0 {
			t.Errorf("%+v: %s", list, asJSON(t, got))
		}
	}

	if s := asJSON(t, set(e.alice, 300)); s != want(e.alice, "Alice Example", false, 300, 390, 0, 13000) {
		t.Errorf("over target: %s", s)
	}
	before := audits()
	if s := asJSON(t, set(e.alice, 300)); s != want(e.alice, "Alice Example", false, 300, 390, 0, 13000) || audits() != before {
		t.Errorf("unchanged: %s, %d events", s, audits()-before)
	}

	var nilMinutes *int64
	_, err = e.svc.SetTarget(e.ctx, e.org.ID, e.actor, e.alice, 2026, nilMinutes)
	wantField(t, err, "target_minutes", "required")
	for _, bad := range []int64{0, -1, MaxTargetMinutes + 1} {
		_, err = e.svc.SetTarget(e.ctx, e.org.ID, e.actor, e.alice, 2026, &bad)
		wantField(t, err, "target_minutes", "range")
	}
	most := int64(MaxTargetMinutes)
	_, err = e.svc.SetTarget(e.ctx, e.org.ID, e.actor, e.alice, 2027, &most)
	e.must(err)
	for _, userID := range []string{e.foreign, ids.New()} {
		if _, err := e.svc.SetTarget(e.ctx, e.org.ID, e.actor, userID, 2026, &most); !errors.Is(err, ErrNotFound) {
			t.Errorf("no membership: %v", err)
		}
	}
	token := e.actor
	token.TokenID = ids.New()
	if _, err := e.svc.SetTarget(e.ctx, e.org.ID, token, e.alice, 2026, &most); !errors.Is(err, ErrForbidden) {
		t.Errorf("token set: %v", err)
	}
	if err := e.svc.RemoveTarget(e.ctx, e.org.ID, token, e.alice, 2026); !errors.Is(err, ErrForbidden) {
		t.Errorf("token remove: %v", err)
	}

	e.must(e.svc.RemoveTarget(e.ctx, e.org.ID, e.actor, e.alice, 2026))
	if err := e.svc.RemoveTarget(e.ctx, e.org.ID, e.actor, e.alice, 2026); !errors.Is(err, ErrNotFound) {
		t.Errorf("second remove: %v", err)
	}

	rows, err := e.db.SQL().Query(`SELECT action, resource_type, resource_id, source, actor_user_id, changes FROM audit_events
		WHERE action LIKE 'annual_hours_target.%' ORDER BY occurred_at, id`)
	e.must(err)
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action, resourceType, resourceID, source, actor, changes string
		e.must(rows.Scan(&action, &resourceType, &resourceID, &source, &actor, &changes))
		if resourceType != "user" || source != "ui" || actor != e.alice {
			t.Errorf("%s %s %s %s", action, resourceType, source, actor)
		}
		got = append(got, action+" "+resourceID+" "+changes)
	}
	e.must(rows.Err())
	events := []string{
		"annual_hours_target.set " + e.bob + ` {"after":60000,"before":null,"year":2026}`,
		"annual_hours_target.set " + e.alice + ` {"after":72000,"before":null,"year":2026}`,
		"annual_hours_target.set " + e.alice + ` {"after":300,"before":72000,"year":2026}`,
		"annual_hours_target.set " + e.alice + ` {"after":527040,"before":null,"year":2027}`,
		"annual_hours_target.removed " + e.alice + ` {"after":null,"before":300,"year":2026}`,
	}
	if strings.Join(got, "\n") != strings.Join(events, "\n") {
		t.Errorf("audit:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(events, "\n"))
	}
}
