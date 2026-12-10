package entries

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/idempotency"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

const stampNow = "2027-01-04T09:00:00.000Z"

type env struct {
	t       *testing.T
	ctx     context.Context
	db      *database.DB
	svc     *Service
	cat     *catalog.Service
	org     Org
	other   Org
	actor   catalog.Actor
	alice   string
	bob     string // member of org
	gone    string // removed member
	off     string // disabled account
	foreign string // member of the other organization only
	cust    catalog.Customer
	web     catalog.Project // billable, with a customer
	admin   catalog.Project // internal, not billable
	dev     catalog.WorkType
	meet    catalog.WorkType
	route   catalog.Route
	clock   time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e := &env{t: t, ctx: ctx, db: db, clock: time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC),
		org: Org{ID: ids.New(), Timezone: "Europe/Amsterdam"}, other: Org{ID: ids.New(), Timezone: "UTC"},
		alice: ids.New(), bob: ids.New(), gone: ids.New(), off: ids.New(), foreign: ids.New()}
	now := func() time.Time { e.clock = e.clock.Add(time.Second); return e.clock }
	e.svc = &Service{DB: db, Now: now}
	e.cat = &catalog.Service{DB: db, Now: now}
	e.actor = catalog.Actor{UserID: e.alice, Source: "ui"}
	e.must(db.Tx(ctx, func(q *dbq.Queries) error {
		for _, u := range [][2]string{{e.alice, "Alice Example"}, {e.bob, "Bob Example"}, {e.gone, "Gone Example"}, {e.off, "Off Example"}, {e.foreign, "Foreign Example"}} {
			if err := q.CreateUser(ctx, dbq.CreateUserParams{ID: u[0], Username: u[0], DisplayName: u[1], CreatedAt: stampNow, UpdatedAt: stampNow}); err != nil {
				return err
			}
		}
		for i, o := range []Org{e.org, e.other} {
			if err := q.CreateOrganization(ctx, dbq.CreateOrganizationParams{ID: o.ID, Name: o.ID, Slug: "o" + strconv.Itoa(i), Timezone: o.Timezone, CreatedAt: stampNow, UpdatedAt: stampNow}); err != nil {
				return err
			}
		}
		for _, m := range [][2]string{{e.org.ID, e.alice}, {e.org.ID, e.bob}, {e.org.ID, e.gone}, {e.org.ID, e.off}, {e.other.ID, e.foreign}, {e.other.ID, e.alice}} {
			if err := q.InsertMembership(ctx, dbq.InsertMembershipParams{OrganizationID: m[0], UserID: m[1], CreatedAt: stampNow}); err != nil {
				return err
			}
		}
		return nil
	}))
	e.exec("UPDATE organization_memberships SET removed_at = ? WHERE user_id = ?", stampNow, e.gone)
	e.exec("UPDATE users SET disabled_at = ? WHERE id = ?", stampNow, e.off)

	e.cust, err = e.cat.CreateCustomer(ctx, e.org.ID, e.actor, catalog.CustomerInput{Name: "Example Customer"})
	e.must(err)
	e.web, err = e.cat.CreateProject(ctx, e.org.ID, e.actor, catalog.ProjectInput{Name: "Website maintenance", CustomerID: &e.cust.ID})
	e.must(err)
	e.admin, err = e.cat.CreateProject(ctx, e.org.ID, e.actor, catalog.ProjectInput{Name: "Internal administration"})
	e.must(err)
	e.dev, err = e.cat.CreateWorkType(ctx, e.org.ID, e.actor, catalog.WorkTypeInput{Name: "Development"})
	e.must(err)
	e.meet, err = e.cat.CreateWorkType(ctx, e.org.ID, e.actor, catalog.WorkTypeInput{Name: "Meetings"})
	e.must(err)
	meters := int64(32500)
	e.route, err = e.cat.CreateRoute(ctx, e.org.ID, e.actor, catalog.RouteInput{Name: "Office", Origin: "Office", Destination: "Example Customer site",
		DistanceMeters: &meters, DefaultProjectID: &e.web.ID})
	e.must(err)
	return e
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	_, err := e.db.SQL().Exec(query, args...)
	e.must(err)
}

func (e *env) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	e.must(e.db.SQL().QueryRow(query, args...).Scan(&n))
	return n
}

// fields parses a request body as the API would.
func fields[T any](t *testing.T, body string, args ...string) T {
	t.Helper()
	for _, a := range args {
		body = strings.Replace(body, "$", a, 1)
	}
	var v T
	dec := json.NewDecoder(strings.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("%s: %v", body, err)
	}
	return v
}

// timeBody is a valid time create body with the given extra members, which
// override the defaults.
func (e *env) timeBody(extra string) TimeFields {
	e.t.Helper()
	m := map[string]any{"project_id": e.web.ID, "work_type_id": e.dev.ID, "work_date": "2027-01-15", "duration_minutes": 60, "description": "Work"}
	return merged[TimeFields](e.t, m, extra)
}

func (e *env) mileageBody(extra string) MileageCreate {
	e.t.Helper()
	m := map[string]any{"project_id": e.web.ID, "work_date": "2027-01-15", "distance_meters": 1000, "origin": "Office", "destination": "Station", "purpose": "Visit"}
	return merged[MileageCreate](e.t, m, extra)
}

// merged applies extra over base; the value "omit" removes a member.
func merged[T any](t *testing.T, base map[string]any, extra string) T {
	t.Helper()
	if extra != "" {
		var over map[string]any
		if err := json.Unmarshal([]byte("{"+extra+"}"), &over); err != nil {
			t.Fatalf("%s: %v", extra, err)
		}
		for k, v := range over {
			if v == "omit" {
				delete(base, k)
			} else {
				base[k] = v
			}
		}
	}
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	return fields[T](t, string(raw))
}

func (e *env) newTime(extra string) TimeEntry {
	e.t.Helper()
	out, _, err := e.svc.CreateTime(e.ctx, e.org, e.actor, e.timeBody(extra), nil)
	e.must(err)
	return out
}

func (e *env) newMileage(extra string) MileageEntry {
	e.t.Helper()
	out, _, err := e.svc.CreateMileage(e.ctx, e.org.ID, e.actor, e.mileageBody(extra), nil)
	e.must(err)
	return out
}

func (e *env) patchTime(id string, version int64, body string) (TimeEntry, error) {
	e.t.Helper()
	return e.svc.UpdateTime(e.ctx, e.org, id, e.actor, version, fields[TimeFields](e.t, body))
}

func (e *env) patchMileage(id string, version int64, body string) (MileageEntry, error) {
	e.t.Helper()
	return e.svc.UpdateMileage(e.ctx, e.org.ID, id, e.actor, version, fields[MileageFields](e.t, body))
}

func wantField(t *testing.T, err error, field, code string) {
	t.Helper()
	var fe *catalog.FieldError
	if !errors.As(err, &fe) || fe.Field != field || fe.Code != code {
		t.Errorf("got %v, want %s %s", err, field, code)
	}
}

func q(s string) string { return strconv.Quote(s) }

func TestCreateTime(t *testing.T) {
	e := newEnv(t)
	got := e.newTime(`"duration_minutes":150,"description":"  Pipelines\nand more  "`)
	if got.Kind != "time" || got.DurationMinutes != 150 || got.Timing != nil || got.User.ID != e.alice || got.User.DisplayName != "Alice Example" ||
		got.Project.Name != "Website maintenance" || got.Customer == nil || got.Customer.ID != e.cust.ID || got.WorkType.ID != e.dev.ID ||
		got.Description != "Pipelines\nand more" || got.BillableOverride != nil || !got.IsBillable || got.State != "unprocessed" ||
		got.Deleted || got.Source != "ui" || got.Version != 1 || got.ProcessedAt != nil {
		t.Fatalf("%+v", got)
	}
	timed := e.newTime(`"duration_minutes":"omit","start_time":"09:00","end_time":"11:30","user_id":` + q(e.bob) + `,"project_id":` + q(e.admin.ID))
	if timed.DurationMinutes != 150 || timed.Timing == nil || *timed.Timing != (Timing{"09:00", "11:30", false, "Europe/Amsterdam"}) ||
		timed.User.ID != e.bob || timed.Customer != nil || timed.IsBillable || timed.State != "non_billable" {
		t.Fatalf("%+v %+v", timed, timed.Timing)
	}
	zoned := e.newTime(`"duration_minutes":"omit","start_time":"22:00","end_time":"06:00","end_next_day":true,"timezone":"UTC"`)
	if zoned.DurationMinutes != 480 || zoned.Timing.Timezone != "UTC" || !zoned.Timing.EndNextDay {
		t.Fatalf("%+v", zoned)
	}
	again, err := e.svc.GetTime(e.ctx, e.org.ID, got.ID, Access{})
	e.must(err)
	if again.Description != got.Description {
		t.Fatal(again)
	}
	if _, err := e.svc.GetTime(e.ctx, e.other.ID, got.ID, Access{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross organization: %v", err)
	}
}

func TestTimeValidation(t *testing.T) {
	e := newEnv(t)
	archived, err := e.cat.CreateProject(e.ctx, e.org.ID, e.actor, catalog.ProjectInput{Name: "Old"})
	e.must(err)
	_, err = e.cat.ArchiveProject(e.ctx, e.org.ID, archived.ID, e.actor, 1)
	e.must(err)
	oldType, err := e.cat.CreateWorkType(e.ctx, e.org.ID, e.actor, catalog.WorkTypeInput{Name: "Old"})
	e.must(err)
	_, err = e.cat.ArchiveWorkType(e.ctx, e.org.ID, oldType.ID, e.actor, 1)
	e.must(err)
	otherProject, err := e.cat.CreateProject(e.ctx, e.other.ID, e.actor, catalog.ProjectInput{Name: "Theirs"})
	e.must(err)
	times := `"duration_minutes":"omit",`
	for _, tc := range []struct{ extra, field, code string }{
		{`"user_id":"nope"`, "user_id", "invalid"},
		{`"user_id":` + q(ids.New()), "user_id", "unavailable"},
		{`"user_id":` + q(e.foreign), "user_id", "unavailable"},
		{`"user_id":` + q(e.gone), "user_id", "unavailable"},
		{`"user_id":` + q(e.off), "user_id", "unavailable"},
		{`"project_id":"omit"`, "project_id", "required"},
		{`"project_id":""`, "project_id", "required"},
		{`"project_id":"x"`, "project_id", "invalid"},
		{`"project_id":` + q(archived.ID), "project_id", "unavailable"},
		{`"project_id":` + q(otherProject.ID), "project_id", "unavailable"},
		{`"work_type_id":"omit"`, "work_type_id", "required"},
		{`"work_type_id":` + q(oldType.ID), "work_type_id", "unavailable"},
		{`"work_date":"omit"`, "work_date", "required"},
		{`"work_date":"2027-02-30"`, "work_date", "invalid"},
		{`"work_date":"1999-12-31"`, "work_date", "invalid"},
		{`"work_date":"2100-01-01"`, "work_date", "invalid"},
		{`"duration_minutes":0`, "duration_minutes", "range"},
		{`"duration_minutes":1441`, "duration_minutes", "range"},
		{`"duration_minutes":"omit"`, "duration_minutes", "required"},
		{`"start_time":"09:00"`, "duration_minutes", "exclusive"},
		{`"end_time":"09:00"`, "duration_minutes", "exclusive"},
		{times + `"start_time":"09:00"`, "end_time", "required"},
		{times + `"end_time":"09:00"`, "start_time", "required"},
		{`"end_next_day":false`, "end_next_day", "exclusive"},
		{`"timezone":"UTC"`, "timezone", "exclusive"},
		{times + `"start_time":"9:00","end_time":"10:00"`, "start_time", "invalid"},
		{times + `"start_time":"09:00","end_time":"24:00"`, "end_time", "invalid"},
		{times + `"start_time":"09:00","end_time":"10:00","timezone":""`, "timezone", "invalid"},
		{times + `"start_time":"09:00","end_time":"10:00","timezone":"Local"`, "timezone", "invalid"},
		{times + `"start_time":"09:00","end_time":"10:00","timezone":"Mars/Olympus"`, "timezone", "invalid"},
		{times + `"work_date":"2027-03-28","start_time":"02:30","end_time":"04:00"`, "start_time", "nonexistent"},
		{times + `"work_date":"2027-03-28","start_time":"01:00","end_time":"02:15"`, "end_time", "nonexistent"},
		{times + `"start_time":"11:00","end_time":"09:00"`, "end_time", "not_after_start"},
		{times + `"start_time":"08:00","end_time":"09:00","end_next_day":true`, "duration_minutes", "range"},
		{`"description":"omit"`, "description", "required"},
		{`"description":"   "`, "description", "required"},
		{`"description":"a\tb"`, "description", "invalid"},
		{`"description":` + q(strings.Repeat("é", 2001)), "description", "invalid"},
		// The first failing field wins, in the documented order.
		{`"user_id":"x","project_id":"x","description":""`, "user_id", "invalid"},
		{`"work_date":"x","duration_minutes":0`, "work_date", "invalid"},
	} {
		_, _, err := e.svc.CreateTime(e.ctx, e.org, e.actor, e.timeBody(tc.extra), nil)
		wantField(t, err, tc.field, tc.code)
	}
	if n := e.count("SELECT COUNT(*) FROM time_entries"); n != 0 {
		t.Fatalf("%d rows after failed creates", n)
	}
	e.newTime(`"description":` + q(strings.Repeat("é", 2000)) + `,"duration_minutes":1440,"work_date":"2000-01-01"`)
}

func TestCreateMileageAndRoutes(t *testing.T) {
	e := newEnv(t)
	got := e.newMileage(`"distance_meters":32500`)
	if got.Kind != "mileage" || got.DistanceMeters != 32500 || got.ReturnTrip || got.Purpose != "Visit" || !got.IsBillable || got.Version != 1 {
		t.Fatalf("%+v", got)
	}
	fromRoute := func(extra string) (MileageEntry, error) {
		body := merged[MileageCreate](t, map[string]any{"route_id": e.route.ID, "work_date": "2027-01-15", "purpose": "Workshop"}, extra)
		out, _, err := e.svc.CreateMileage(e.ctx, e.org.ID, e.actor, body, nil)
		return out, err
	}
	ret, err := fromRoute(`"return_trip":true`)
	e.must(err)
	if ret.Origin != "Office" || ret.Destination != "Example Customer site" || ret.DistanceMeters != 65000 || !ret.ReturnTrip || ret.Project.ID != e.web.ID {
		t.Fatalf("%+v", ret)
	}
	one, err := fromRoute("")
	e.must(err)
	if one.DistanceMeters != 32500 {
		t.Fatal(one.DistanceMeters)
	}
	sent, err := fromRoute(`"return_trip":true,"distance_meters":70000,"origin":"Home","destination":"Depot","project_id":` + q(e.admin.ID))
	e.must(err)
	if sent.DistanceMeters != 70000 || sent.Origin != "Home" || sent.Destination != "Depot" || sent.Project.ID != e.admin.ID || sent.IsBillable {
		t.Fatalf("%+v", sent)
	}
	_, err = fromRoute(`"origin":""`)
	wantField(t, err, "origin", "required")

	long := int64(1_500_000)
	bare, err := e.cat.CreateRoute(e.ctx, e.org.ID, e.actor, catalog.RouteInput{Name: "Far", Origin: "A", Destination: "B", DistanceMeters: &long})
	e.must(err)
	_, err = fromRoute(`"route_id":` + q(bare.ID))
	wantField(t, err, "project_id", "required")
	_, err = fromRoute(`"return_trip":true,"project_id":` + q(e.web.ID) + `,"route_id":` + q(bare.ID))
	wantField(t, err, "distance_meters", "range")
	_, err = fromRoute(`"route_id":"x","purpose":""`)
	wantField(t, err, "route_id", "invalid")
	_, err = fromRoute(`"route_id":` + q(ids.New()))
	wantField(t, err, "route_id", "unavailable")
	_, err = e.cat.ArchiveProject(e.ctx, e.org.ID, e.web.ID, e.actor, e.web.Version)
	e.must(err)
	_, err = fromRoute("")
	wantField(t, err, "project_id", "unavailable")
	_, err = e.cat.ArchiveRoute(e.ctx, e.org.ID, e.route.ID, e.actor, 1)
	e.must(err)
	_, err = fromRoute("")
	wantField(t, err, "route_id", "unavailable")

	for _, tc := range []struct{ extra, field, code string }{
		{`"project_id":"omit"`, "project_id", "required"},
		{`"distance_meters":"omit"`, "distance_meters", "required"},
		{`"distance_meters":0`, "distance_meters", "range"},
		{`"distance_meters":2000001`, "distance_meters", "range"},
		{`"origin":"omit"`, "origin", "required"},
		{`"origin":"a\nb"`, "origin", "invalid"},
		{`"destination":"omit"`, "destination", "required"},
		{`"destination":` + q(strings.Repeat("x", 201)), "destination", "invalid"},
		{`"purpose":""`, "purpose", "required"},
		{`"purpose":` + q(strings.Repeat("x", 501)), "purpose", "invalid"},
		{`"purpose":"a\rb"`, "purpose", "invalid"},
	} {
		body := e.mileageBody(`"project_id":` + q(e.admin.ID))
		over := e.mileageBody(tc.extra)
		if tc.field != "project_id" {
			over.ProjectID = body.ProjectID
		}
		_, _, err := e.svc.CreateMileage(e.ctx, e.org.ID, e.actor, over, nil)
		wantField(t, err, tc.field, tc.code)
	}
}

func TestRegistration(t *testing.T) {
	e := newEnv(t)
	tf, mf := e.timeBody(""), e.mileageBody("")
	out, _, err := e.svc.Register(e.ctx, e.org, e.actor, &tf, &mf, nil)
	e.must(err)
	if out.TimeEntry.Description != "Work" || out.MileageEntry.Purpose != "Visit" {
		t.Fatalf("%+v", out)
	}
	if n := e.count("SELECT COUNT(*) FROM audit_events WHERE action IN ('time_entry.created', 'mileage_entry.created')"); n != 2 {
		t.Fatalf("%d events", n)
	}
	badTime, badMileage := e.timeBody(`"description":""`), e.mileageBody(`"distance_meters":0`)
	_, _, err = e.svc.Register(e.ctx, e.org, e.actor, &badTime, &badMileage, nil)
	wantField(t, err, "time.description", "required")
	_, _, err = e.svc.Register(e.ctx, e.org, e.actor, &tf, &badMileage, nil)
	wantField(t, err, "mileage.distance_meters", "range")
	_, _, err = e.svc.Register(e.ctx, e.org, e.actor, nil, &mf, nil)
	wantField(t, err, "time", "required")
	_, _, err = e.svc.Register(e.ctx, e.org, e.actor, &tf, nil, nil)
	wantField(t, err, "mileage", "required")

	// The second insert fails after the first succeeded: nothing stays.
	e.exec("CREATE TRIGGER fail_mileage BEFORE INSERT ON mileage_entries BEGIN SELECT RAISE(ABORT, 'forced'); END")
	_, _, err = e.svc.Register(e.ctx, e.org, e.actor, &tf, &mf, nil)
	if err == nil || !strings.Contains(err.Error(), "forced") {
		t.Fatalf("%v", err)
	}
	if a, b := e.count("SELECT COUNT(*) FROM time_entries"), e.count("SELECT COUNT(*) FROM mileage_entries"); a != 1 || b != 1 {
		t.Fatalf("time %d mileage %d", a, b)
	}
}

func TestBillability(t *testing.T) {
	e := newEnv(t)
	rule := func(project catalog.Project, billable string) catalog.Project {
		t.Helper()
		p, err := e.cat.GetProject(e.ctx, e.org.ID, project.ID)
		e.must(err)
		_, err = e.cat.SetRule(e.ctx, e.org.ID, project.ID, e.meet.ID, e.actor, p.Version, fields[catalog.Opt[bool]](t, billable))
		e.must(err)
		return p
	}
	rule(e.web, "false")
	meeting := e.newTime(`"work_type_id":` + q(e.meet.ID))
	no := e.newTime(`"billable_override":false`)
	yes := e.newTime(`"project_id":` + q(e.admin.ID) + `,"billable_override":true`)
	plain := e.newTime("")
	if meeting.IsBillable || no.IsBillable || *no.BillableOverride || !yes.IsBillable || !*yes.BillableOverride || !plain.IsBillable {
		t.Fatalf("%v %v %v %v", meeting.IsBillable, no.IsBillable, yes.IsBillable, plain.IsBillable)
	}
	// Later rule and default changes never touch stored entries.
	rule(e.web, "true")
	p, err := e.cat.GetProject(e.ctx, e.org.ID, e.web.ID)
	e.must(err)
	off := false
	_, err = e.cat.UpdateProject(e.ctx, e.org.ID, e.web.ID, e.actor, p.Version, catalog.ProjectPatch{TimeBillableDefault: &off, MileageBillableDefault: &off})
	e.must(err)
	for _, entry := range []TimeEntry{meeting, plain} {
		got, err := e.svc.GetTime(e.ctx, e.org.ID, entry.ID, Access{})
		e.must(err)
		if got.IsBillable != entry.IsBillable {
			t.Fatal("stored billability changed")
		}
	}
	// (e) unrelated changes keep it.
	got, err := e.patchTime(plain.ID, 1, `{"description":"Other","duration_minutes":5,"work_date":"2027-01-16","user_id":`+q(e.bob)+`}`)
	e.must(err)
	if !got.IsBillable {
		t.Fatal("kept billability changed")
	}
	// (d) a changed project or work type re-resolves without an override.
	got, err = e.patchTime(plain.ID, got.Version, `{"work_type_id":`+q(e.meet.ID)+`}`)
	e.must(err)
	if !got.IsBillable { // the Meetings rule is true now
		t.Fatal("re-resolved with the rule")
	}
	got, err = e.patchTime(plain.ID, got.Version, `{"work_type_id":`+q(e.dev.ID)+`}`)
	e.must(err)
	if got.IsBillable { // the project default is false now
		t.Fatal("re-resolved with the default")
	}
	// (a) an override wins, and (c) stays when the project changes.
	got, err = e.patchTime(plain.ID, got.Version, `{"billable_override":true}`)
	e.must(err)
	got, err = e.patchTime(plain.ID, got.Version, `{"project_id":`+q(e.admin.ID)+`}`)
	e.must(err)
	if !got.IsBillable || got.BillableOverride == nil || !*got.BillableOverride {
		t.Fatalf("%+v", got)
	}
	// (b) null resets to the current rules, also without an override.
	got, err = e.patchTime(plain.ID, got.Version, `{"billable_override":null}`)
	e.must(err)
	if got.IsBillable || got.BillableOverride != nil {
		t.Fatalf("%+v", got)
	}
	got, err = e.patchTime(meeting.ID, 1, `{"billable_override":null}`)
	e.must(err)
	if !got.IsBillable || got.Version != 2 {
		t.Fatalf("%+v", got)
	}
	// Mileage follows the project's mileage default.
	m := e.newMileage("")
	if m.IsBillable {
		t.Fatal("default is off")
	}
	mg, err := e.patchMileage(m.ID, 1, `{"billable_override":true,"project_id":`+q(e.admin.ID)+`}`)
	e.must(err)
	mg, err = e.patchMileage(m.ID, mg.Version, `{"billable_override":null}`)
	e.must(err)
	if mg.IsBillable {
		t.Fatal("reset to the internal project's default")
	}
}

func TestPatchTiming(t *testing.T) {
	e := newEnv(t)
	entry := e.newTime(`"duration_minutes":"omit","start_time":"01:00","end_time":"03:30","timezone":"Europe/Amsterdam","work_date":"2027-03-27"`)
	if entry.DurationMinutes != 150 {
		t.Fatal(entry.DurationMinutes)
	}
	got, err := e.patchTime(entry.ID, 1, `{"work_date":"2027-03-28"}`)
	e.must(err)
	if got.DurationMinutes != 90 || got.Timing.StartTime != "01:00" {
		t.Fatalf("recomputed on the new date: %+v", got)
	}
	gap := e.newTime(`"duration_minutes":"omit","start_time":"02:30","end_time":"04:00"`)
	_, err = e.patchTime(gap.ID, 1, `{"work_date":"2027-03-28"}`)
	wantField(t, err, "start_time", "nonexistent")
	over := e.newTime(`"duration_minutes":"omit","start_time":"00:00","end_time":"00:00","end_next_day":true`)
	_, err = e.patchTime(over.ID, 1, `{"work_date":"2027-10-31"}`)
	wantField(t, err, "duration_minutes", "range")

	// Duration switches mode and clears the times.
	got, err = e.patchTime(entry.ID, got.Version, `{"duration_minutes":30}`)
	e.must(err)
	if got.Timing != nil || got.DurationMinutes != 30 {
		t.Fatalf("%+v", got)
	}
	// From duration mode the zone defaults to the organization's.
	got, err = e.patchTime(entry.ID, got.Version, `{"start_time":"09:00","end_time":"10:00"}`)
	e.must(err)
	if got.Timing.Timezone != "Europe/Amsterdam" || got.DurationMinutes != 60 {
		t.Fatalf("%+v", got.Timing)
	}
	got, err = e.patchTime(entry.ID, got.Version, `{"start_time":"09:00","end_time":"08:00","end_next_day":true,"timezone":"UTC"}`)
	e.must(err)
	if got.DurationMinutes != 1380 {
		t.Fatal(got.DurationMinutes)
	}
	// An omitted flag becomes false and an omitted zone stays the stored one.
	got, err = e.patchTime(entry.ID, got.Version, `{"start_time":"09:00","end_time":"09:45"}`)
	e.must(err)
	if *got.Timing != (Timing{"09:00", "09:45", false, "UTC"}) {
		t.Fatalf("%+v", got.Timing)
	}
	for body, want := range map[string][2]string{
		`{"duration_minutes":5,"start_time":"09:00"}`:                   {"duration_minutes", "exclusive"},
		`{"start_time":"09:00"}`:                                        {"end_time", "required"},
		`{"end_time":"09:00"}`:                                          {"start_time", "required"},
		`{"end_next_day":true}`:                                         {"end_next_day", "exclusive"},
		`{"timezone":"UTC"}`:                                            {"timezone", "exclusive"},
		`{"duration_minutes":null}`:                                     {"duration_minutes", "invalid"},
		`{"duration_minutes":0}`:                                        {"duration_minutes", "range"},
		`{"start_time":null,"end_time":"10:00"}`:                        {"start_time", "invalid"},
		`{"start_time":"09:00","end_time":"10:00","timezone":null}`:     {"timezone", "invalid"},
		`{"start_time":"09:00","end_time":"10:00","end_next_day":null}`: {"end_next_day", "invalid"},
		`{"user_id":null}`:                                              {"user_id", "invalid"},
		`{"project_id":null}`:                                           {"project_id", "invalid"},
		`{"work_type_id":""}`:                                           {"work_type_id", "required"},
		`{"work_date":null}`:                                            {"work_date", "invalid"},
		`{"description":null}`:                                          {"description", "invalid"},
		`{"description":""}`:                                            {"description", "required"},
		`{"user_id":` + q(e.gone) + `}`:                                 {"user_id", "unavailable"},
		`{"project_id":"x","description":""}`:                           {"project_id", "invalid"},
	} {
		_, err := e.patchTime(entry.ID, got.Version, body)
		wantField(t, err, want[0], want[1])
	}
}

func TestPatchKeepsUnavailableReferences(t *testing.T) {
	e := newEnv(t)
	entry := e.newTime(`"user_id":` + q(e.bob))
	mile := e.newMileage(`"user_id":` + q(e.bob))
	_, err := e.cat.ArchiveProject(e.ctx, e.org.ID, e.web.ID, e.actor, e.web.Version)
	e.must(err)
	_, err = e.cat.ArchiveWorkType(e.ctx, e.org.ID, e.dev.ID, e.actor, 1)
	e.must(err)
	e.exec("UPDATE organization_memberships SET removed_at = ? WHERE user_id = ?", stampNow, e.bob)
	got, err := e.patchTime(entry.ID, 1, `{"description":"Edited","user_id":`+q(e.bob)+`,"project_id":`+q(e.web.ID)+`,"work_type_id":`+q(e.dev.ID)+`}`)
	e.must(err)
	if !got.Project.Archived || !got.WorkType.Archived || got.User.ID != e.bob || got.Version != 2 {
		t.Fatalf("%+v", got)
	}
	m, err := e.patchMileage(mile.ID, 1, `{"purpose":"Edited"}`)
	e.must(err)
	if !m.Project.Archived || m.Purpose != "Edited" {
		t.Fatalf("%+v", m)
	}
	// Restoring does not check availability either.
	_, err = e.svc.DeleteTime(e.ctx, e.org.ID, entry.ID, e.actor, 2)
	e.must(err)
	_, err = e.svc.RestoreTime(e.ctx, e.org.ID, entry.ID, e.actor, 3)
	e.must(err)
}

func TestPatchMileage(t *testing.T) {
	e := newEnv(t)
	m := e.newMileage("")
	got, err := e.patchMileage(m.ID, 1, `{"return_trip":true}`)
	e.must(err)
	if got.DistanceMeters != 1000 || !got.ReturnTrip || got.Version != 2 {
		t.Fatalf("the distance is never derived: %+v", got)
	}
	for body, want := range map[string][2]string{
		`{"distance_meters":null}`: {"distance_meters", "invalid"},
		`{"distance_meters":0}`:    {"distance_meters", "range"},
		`{"origin":""}`:            {"origin", "required"},
		`{"destination":null}`:     {"destination", "invalid"},
		`{"return_trip":null}`:     {"return_trip", "invalid"},
		`{"purpose":"a\u0000"}`:    {"purpose", "invalid"},
	} {
		_, err := e.patchMileage(m.ID, 2, body)
		wantField(t, err, want[0], want[1])
	}
}

func TestVersionsDeleteRestoreAndProcessedLock(t *testing.T) {
	e := newEnv(t)
	entry, mile := e.newTime(""), e.newMileage("")
	events := func(id string) int { return e.count("SELECT COUNT(*) FROM audit_events WHERE resource_id = ?", id) }

	// A PATCH without changes keeps the version and writes no event.
	got, err := e.patchTime(entry.ID, 1, `{"description":" Work ","duration_minutes":60,"project_id":`+q(e.web.ID)+`}`)
	e.must(err)
	if got.Version != 1 || events(entry.ID) != 1 {
		t.Fatalf("%d %d", got.Version, events(entry.ID))
	}
	if _, err := e.patchTime(entry.ID, 2, `{"description":""}`); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("version before validation: %v", err)
	}
	if _, err := e.patchTime(ids.New(), 1, `{}`); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	got, err = e.patchTime(entry.ID, 1, `{"description":"New"}`)
	e.must(err)
	if got.Version != 2 || got.UpdatedAt == got.CreatedAt {
		t.Fatalf("%+v", got)
	}

	if _, err := e.svc.DeleteTime(e.ctx, e.org.ID, entry.ID, e.actor, 1); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("%v", err)
	}
	del, err := e.svc.DeleteTime(e.ctx, e.org.ID, entry.ID, e.actor, 2)
	e.must(err)
	if !del.Deleted || del.Version != 3 {
		t.Fatalf("%+v", del)
	}
	if _, err := e.svc.GetTime(e.ctx, e.org.ID, entry.ID, Access{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	if _, err := e.patchTime(entry.ID, 3, `{}`); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
	again, err := e.svc.DeleteTime(e.ctx, e.org.ID, entry.ID, e.actor, 3)
	e.must(err)
	if again.Version != 3 || events(entry.ID) != 3 {
		t.Fatalf("delete twice: %d %d", again.Version, events(entry.ID))
	}
	back, err := e.svc.RestoreTime(e.ctx, e.org.ID, entry.ID, e.actor, 3)
	e.must(err)
	if back.Deleted || back.Version != 4 {
		t.Fatalf("%+v", back)
	}
	noop, err := e.svc.RestoreTime(e.ctx, e.org.ID, entry.ID, e.actor, 4)
	e.must(err)
	if noop.Version != 4 || events(entry.ID) != 4 {
		t.Fatalf("restore twice: %d", noop.Version)
	}

	// Processed entries are locked, after the version check and before
	// field validation.
	e.exec("UPDATE time_entries SET processed_at = ?, processed_by = ? WHERE id = ?", stampNow, e.alice, entry.ID)
	e.exec("UPDATE mileage_entries SET processed_at = ?, processed_by = ? WHERE id = ?", stampNow, e.alice, mile.ID)
	if _, err := e.patchTime(entry.ID, 1, `{}`); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("%v", err)
	}
	for name, err := range map[string]error{
		"patch time":      second(e.patchTime(entry.ID, 4, `{"description":""}`)),
		"delete time":     second(e.svc.DeleteTime(e.ctx, e.org.ID, entry.ID, e.actor, 4)),
		"restore time":    second(e.svc.RestoreTime(e.ctx, e.org.ID, entry.ID, e.actor, 4)),
		"patch mileage":   second(e.patchMileage(mile.ID, 1, `{"purpose":"x"}`)),
		"delete mileage":  second(e.svc.DeleteMileage(e.ctx, e.org.ID, mile.ID, e.actor, 1)),
		"restore mileage": second(e.svc.RestoreMileage(e.ctx, e.org.ID, mile.ID, e.actor, 1)),
	} {
		if !errors.Is(err, ErrProcessed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	locked, err := e.svc.GetTime(e.ctx, e.org.ID, entry.ID, Access{})
	e.must(err)
	if locked.State != "processed" || locked.ProcessedAt == nil || locked.Version != 4 {
		t.Fatalf("%+v", locked)
	}
}

func second[T any](_ T, err error) error { return err }

func TestHistory(t *testing.T) {
	e := newEnv(t)
	entry := e.newTime("")
	_, err := e.patchTime(entry.ID, 1, `{"description":"New"}`)
	e.must(err)
	_, err = e.svc.DeleteTime(e.ctx, e.org.ID, entry.ID, e.actor, 2)
	e.must(err)
	e.exec(`INSERT INTO audit_events (id, occurred_at, organization_id, actor_kind, source, action, resource_type, resource_id)
	        VALUES (?, '2099-01-01T00:00:00.000Z', ?, 'operator', 'cli', 'time_entry.restored', 'time_entry', ?)`, ids.New(), e.org.ID, entry.ID)
	items, err := e.svc.History(e.ctx, e.org.ID, KindTime, entry.ID, Access{})
	e.must(err)
	raw, err := json.Marshal(items)
	e.must(err)
	if len(items) != 4 || items[0].Action != "created" || items[1].Action != "updated" || items[2].Action != "deleted" || items[3].Action != "restored" {
		t.Fatal(string(raw))
	}
	for _, want := range []string{
		`"actor":{"kind":"user","id":` + q(e.alice) + `,"display_name":"Alice Example"},"source":"ui"`,
		`"changes":{"after":{"description":"New"},"before":{"description":"Work"}}`,
		`"action":"deleted","actor":{"kind":"user","id":` + q(e.alice) + `,"display_name":"Alice Example"},"source":"ui","changes":null`,
		`"actor":{"kind":"operator"},"source":"cli"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("missing %s in %s", want, raw)
		}
	}
	created := string(items[0].Changes)
	for _, key := range []string{"user_id", "project_id", "work_type_id", "work_date", "duration_minutes", "start_time", "end_time", "end_next_day", "timezone", "description", "billable_override", "is_billable"} {
		if !strings.Contains(created, `"`+key+`":`) {
			t.Errorf("create event lacks %s: %s", key, created)
		}
	}
	m := e.newMileage("")
	mh, err := e.svc.History(e.ctx, e.org.ID, KindMileage, m.ID, Access{})
	e.must(err)
	for _, key := range []string{"user_id", "project_id", "work_date", "distance_meters", "origin", "destination", "return_trip", "purpose", "billable_override", "is_billable"} {
		if !strings.Contains(string(mh[0].Changes), `"`+key+`":`) {
			t.Errorf("create event lacks %s: %s", key, mh[0].Changes)
		}
	}
	for _, tc := range [][2]string{{e.other.ID, entry.ID}, {e.org.ID, m.ID}, {e.org.ID, ids.New()}} {
		if _, err := e.svc.History(e.ctx, tc[0], KindTime, tc[1], Access{}); !errors.Is(err, ErrNotFound) {
			t.Errorf("%v: %v", tc, err)
		}
	}
}

func TestListSearchAndTotals(t *testing.T) {
	e := newEnv(t)
	a := e.newTime(`"description":"Café pipelines","work_date":"2027-01-10","duration_minutes":30`)
	b := e.newTime(`"description":"Planning","work_date":"2027-01-12","project_id":` + q(e.admin.ID) + `,"work_type_id":` + q(e.meet.ID) + `,"user_id":` + q(e.bob))
	c := e.newMileage(`"work_date":"2027-01-11","origin":"Harbour","destination":"Depot","purpose":"Delivery","distance_meters":4000`)
	d := e.newTime(`"description":"Same day later","work_date":"2027-01-10","duration_minutes":15`)
	deleted := e.newTime(`"description":"Gone"`)
	_, err := e.svc.DeleteTime(e.ctx, e.org.ID, deleted.ID, e.actor, 1)
	e.must(err)
	e.exec("UPDATE mileage_entries SET processed_at = ?, processed_by = ? WHERE id = ?", stampNow, e.alice, c.ID)

	list := func(p ListParams) (string, Page) {
		t.Helper()
		if p.Limit == 0 {
			p.Limit = 50
		}
		page, err := e.svc.List(e.ctx, e.org.ID, Access{}, p)
		e.must(err)
		names := map[string]string{a.ID: "a", b.ID: "b", c.ID: "c", d.ID: "d", deleted.ID: "x"}
		var got string
		for _, item := range page.Items {
			switch v := item.(type) {
			case TimeEntry:
				got += names[v.ID]
			case MileageEntry:
				got += names[v.ID]
			}
		}
		return got, page
	}
	got, page := list(ListParams{})
	if got != "bcda" || page.NextOffset != nil || page.Totals != (Totals{Count: 4, TimeMinutes: 105, MileageMeters: 4000}) {
		t.Fatalf("%s %+v", got, page)
	}
	if got, _ := list(ListParams{Ascending: true}); got != "adcb" {
		t.Fatal(got)
	}
	got, page = list(ListParams{Limit: 3})
	if got != "bcd" || page.NextOffset == nil || *page.NextOffset != 3 || page.Totals.Count != 4 || page.Totals.TimeMinutes != 105 {
		t.Fatalf("%s %+v", got, page)
	}
	got, page = list(ListParams{Limit: 3, Offset: 3})
	if got != "a" || page.NextOffset != nil {
		t.Fatalf("%s %+v", got, page)
	}
	for name, tc := range map[string]struct {
		f    Filter
		want string
	}{
		"time":             {Filter{Kind: KindTime}, "bda"},
		"mileage":          {Filter{Kind: KindMileage}, "c"},
		"from":             {Filter{DateFrom: "2027-01-11"}, "bc"},
		"to":               {Filter{DateTo: "2027-01-11"}, "cda"},
		"user":             {Filter{UserID: e.bob}, "b"},
		"customer":         {Filter{Customer: e.cust.ID}, "cda"},
		"internal":         {Filter{Customer: "none"}, "b"},
		"project":          {Filter{ProjectID: e.admin.ID}, "b"},
		"work type":        {Filter{WorkTypeID: e.dev.ID}, "da"},
		"non billable":     {Filter{State: "non_billable"}, "b"},
		"unprocessed":      {Filter{State: "unprocessed"}, "da"},
		"processed":        {Filter{State: "processed"}, "c"},
		"unknown id":       {Filter{ProjectID: ids.New()}, ""},
		"description":      {Filter{Query: " CAFÉ "}, "a"},
		"purpose":          {Filter{Query: "deliv"}, "c"},
		"origin":           {Filter{Query: "harbour"}, "c"},
		"destination":      {Filter{Query: "depot"}, "c"},
		"project name":     {Filter{Query: "internal admin"}, "b"},
		"customer name":    {Filter{Query: "example cust"}, "cda"},
		"no match":         {Filter{Query: "zzz"}, ""},
		"blank query":      {Filter{Query: "  "}, "bcda"},
		"combined filters": {Filter{Kind: KindTime, Customer: e.cust.ID, Query: "same"}, "d"},
	} {
		got, page := list(ListParams{Filter: tc.f})
		if got != tc.want || page.Totals.Count != int64(len(tc.want)) {
			t.Errorf("%s: %q (%d), want %q", name, got, page.Totals.Count, tc.want)
		}
		if page.Items == nil {
			t.Errorf("%s: nil items", name)
		}
	}
	_, err = e.cat.UpdateProject(e.ctx, e.org.ID, e.admin.ID, e.actor, e.admin.Version, catalog.ProjectPatch{Name: ptr("Back office")})
	e.must(err)
	if got, _ := list(ListParams{Filter: Filter{Query: "back off"}}); got != "b" {
		t.Fatalf("renamed project: %q", got)
	}
	// A changed text is found by its new value only.
	_, err = e.patchMileage(c.ID, 1, `{}`)
	if !errors.Is(err, ErrProcessed) {
		t.Fatal(err)
	}
	_, err = e.patchTime(a.ID, 1, `{"description":"Refactoring"}`)
	e.must(err)
	if got, _ := list(ListParams{Filter: Filter{Query: "café"}}); got != "" {
		t.Fatal(got)
	}
	// Another organization sees nothing.
	other, err := e.svc.List(e.ctx, e.other.ID, Access{}, ListParams{Limit: 50})
	e.must(err)
	if len(other.Items) != 0 || other.Totals.Count != 0 {
		t.Fatalf("%+v", other)
	}
}

func ptr[T any](v T) *T { return &v }

func TestCSV(t *testing.T) {
	e := newEnv(t)
	a := e.newTime(`"description":"=SUM(A1), \"quoted\"\nsecond line","work_date":"2027-01-10","duration_minutes":"omit","start_time":"09:00","end_time":"11:30"`)
	b := e.newMileage(`"work_date":"2027-01-11","distance_meters":32500,"purpose":"-5 km detour","origin":"@home","destination":"+1","return_trip":true,"billable_override":false,"project_id":` + q(e.admin.ID))
	deleted := e.newTime("")
	_, err := e.svc.DeleteTime(e.ctx, e.org.ID, deleted.ID, e.actor, 1)
	e.must(err)
	var buf bytes.Buffer
	e.must(e.svc.WriteCSV(e.ctx, &buf, e.org.ID, Access{}, Filter{}))
	raw := buf.String()
	if !strings.HasPrefix(raw, "\ufeffkind,entry_id,work_date,user,customer,project,work_type,duration_minutes,distance_meters,distance_km,origin,destination,return_trip,description,billable,billable_override,state,processed_at,created_at,updated_at,source\r\n") {
		t.Fatalf("%q", raw)
	}
	records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(raw, "\ufeff"))).ReadAll()
	e.must(err)
	want := [][]string{
		{"time", a.ID, "2027-01-10", "Alice Example", "Example Customer", "Website maintenance", "Development", "150", "", "", "", "", "", "'=SUM(A1), \"quoted\"\nsecond line", "true", "", "unprocessed", "", a.CreatedAt, a.UpdatedAt, "ui"},
		{"mileage", b.ID, "2027-01-11", "Alice Example", "", "Internal administration", "", "", "32500", "32.5", "'@home", "'+1", "true", "'-5 km detour", "false", "false", "non_billable", "", b.CreatedAt, b.UpdatedAt, "ui"},
	}
	if len(records) != 3 {
		t.Fatalf("%v", records)
	}
	for i, w := range want {
		if strings.Join(records[i+1], "|") != strings.Join(w, "|") {
			t.Errorf("row %d:\n got %q\nwant %q", i, records[i+1], w)
		}
	}
	for meters, km := range map[int64]string{32500: "32.5", 1: "0.001", 4000: "4", 2000000: "2000", 1010: "1.01"} {
		if got := distanceKM(meters); got != km {
			t.Errorf("%d: %s", meters, got)
		}
	}
	for in, out := range map[string]string{"=a": "'=a", "+a": "'+a", "-a": "'-a", "@a": "'@a", "\ta": "'\ta", "\ra": "'\ra", "a=b": "a=b", "": ""} {
		if got := safeCell(in); got != out {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestCSVTooLarge(t *testing.T) {
	e := newEnv(t)
	e.exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
	        INSERT INTO time_entries (id, organization_id, user_id, project_id, work_type_id, work_date, duration_minutes, description, search_key, is_billable,
	                                  created_at, created_by, created_source, updated_at, updated_by, updated_source)
	        SELECT 'row-' || i, ?, ?, ?, ?, '2027-01-15', 1, 'd', 'd', 1, ?, ?, 'ui', ?, ?, 'ui' FROM n`,
		MaxExportRows+1, e.org.ID, e.alice, e.web.ID, e.dev.ID, stampNow, e.alice, stampNow, e.alice)
	var buf bytes.Buffer
	if err := e.svc.WriteCSV(e.ctx, &buf, e.org.ID, Access{}, Filter{}); !errors.Is(err, ErrExportTooLarge) || buf.Len() != 0 {
		t.Fatalf("%v, %d bytes", err, buf.Len())
	}
	e.exec("DELETE FROM time_entries WHERE id = 'row-1'")
	e.must(e.svc.WriteCSV(e.ctx, &buf, e.org.ID, Access{}, Filter{}))
	if got := strings.Count(buf.String(), "\r\n"); got != MaxExportRows+1 {
		t.Fatalf("%d lines", got)
	}
}

func TestIdempotentCreate(t *testing.T) {
	e := newEnv(t)
	idem := func(digest string) *Idempotency {
		return &Idempotency{Scope: idempotency.Scope{OrgID: e.org.ID, Principal: "user:" + e.alice, Operation: "time_entries.create", Key: "k"}, Digest: digest,
			Render: func(v any) ([]byte, error) { return json.Marshal(v) }}
	}
	first, stored, err := e.svc.CreateTime(e.ctx, e.org, e.actor, e.timeBody(""), idem("d1"))
	e.must(err)
	if stored == nil || stored.Replayed || stored.Status != 201 || !strings.Contains(string(stored.Body), first.ID) {
		t.Fatalf("%+v", stored)
	}
	// A replay does not validate again.
	_, err = e.cat.ArchiveProject(e.ctx, e.org.ID, e.web.ID, e.actor, e.web.Version)
	e.must(err)
	_, replay, err := e.svc.CreateTime(e.ctx, e.org, e.actor, e.timeBody(""), idem("d1"))
	e.must(err)
	if !replay.Replayed || !bytes.Equal(replay.Body, stored.Body) {
		t.Fatalf("%+v", replay)
	}
	if _, _, err := e.svc.CreateTime(e.ctx, e.org, e.actor, e.timeBody(`"description":""`), idem("d2")); !errors.Is(err, idempotency.ErrKeyReused) {
		t.Fatalf("%v", err)
	}
	if n := e.count("SELECT COUNT(*) FROM time_entries"); n != 1 {
		t.Fatalf("%d rows", n)
	}
	// A failed create stores nothing.
	other := idem("d3")
	other.Scope.Key = "k2"
	_, _, err = e.svc.CreateTime(e.ctx, e.org, e.actor, e.timeBody(""), other)
	wantField(t, err, "project_id", "unavailable")
	if n := e.count("SELECT COUNT(*) FROM idempotency_keys"); n != 1 {
		t.Fatalf("%d keys", n)
	}
}

func TestEmptyOptionalReferencesAreRequired(t *testing.T) {
	e := newEnv(t)
	_, _, err := e.svc.CreateTime(e.ctx, e.org, e.actor, e.timeBody(`"user_id":""`), nil)
	wantField(t, err, "user_id", "required")
	_, _, err = e.svc.CreateMileage(e.ctx, e.org.ID, e.actor, e.mileageBody(`"user_id":""`), nil)
	wantField(t, err, "user_id", "required")
	_, _, err = e.svc.CreateMileage(e.ctx, e.org.ID, e.actor, e.mileageBody(`"route_id":""`), nil)
	wantField(t, err, "route_id", "required")
}

func TestTodayUsesTheOrganizationZone(t *testing.T) {
	s := &Service{Now: func() time.Time { return time.Date(2027, 1, 14, 23, 30, 0, 0, time.UTC) }}
	for zone, want := range map[string]string{"Europe/Amsterdam": "2027-01-15", "UTC": "2027-01-14", "America/New_York": "2027-01-14"} {
		if got := s.Today(zone); got != want {
			t.Errorf("%s: %s, want %s", zone, got, want)
		}
	}
}
