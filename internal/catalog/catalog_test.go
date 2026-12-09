package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

const stampNow = "2027-01-04T09:00:00.000Z"

type env struct {
	t        *testing.T
	svc      *Service
	db       *database.DB
	orgA     string
	orgB     string
	actor    Actor
	otherOrg Actor
	clock    time.Time
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := database.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e := &env{t: t, db: db, orgA: "0193c1d0-0000-7aaa-8bbb-00000000000a", orgB: "0193c1d0-0000-7aaa-8bbb-00000000000b",
		clock: time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC)}
	e.svc = &Service{DB: db, Now: func() time.Time { e.clock = e.clock.Add(time.Second); return e.clock }}
	ctx := context.Background()
	err = db.Tx(ctx, func(q *dbq.Queries) error {
		if err := q.CreateUser(ctx, dbq.CreateUserParams{ID: "u1", Username: "alice", DisplayName: "Alice", CreatedAt: stampNow, UpdatedAt: stampNow}); err != nil {
			return err
		}
		for _, id := range []string{e.orgA, e.orgB} {
			if err := q.CreateOrganization(ctx, dbq.CreateOrganizationParams{ID: id, Name: id[len(id)-1:], Slug: "org-" + id[len(id)-1:],
				Timezone: "Europe/Amsterdam", CreatedAt: stampNow, UpdatedAt: stampNow}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	e.actor = Actor{UserID: "u1", Source: "ui"}
	return e
}

func (e *env) customer(org, name string) Customer {
	e.t.Helper()
	c, err := e.svc.CreateCustomer(context.Background(), org, e.actor, CustomerInput{Name: name})
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

func (e *env) project(org, name string, customerID *string) Project {
	e.t.Helper()
	p, err := e.svc.CreateProject(context.Background(), org, e.actor, ProjectInput{Name: name, CustomerID: customerID})
	if err != nil {
		e.t.Fatal(err)
	}
	return p
}

func (e *env) workType(org, name string) WorkType {
	e.t.Helper()
	w, err := e.svc.CreateWorkType(context.Background(), org, e.actor, WorkTypeInput{Name: name})
	if err != nil {
		e.t.Fatal(err)
	}
	return w
}

type auditRow struct {
	Action, ResourceType, ResourceID, Source string
	Changes                                  map[string]any
	Raw                                      string
}

func (e *env) audits() []auditRow {
	e.t.Helper()
	rows, err := e.db.SQL().Query(`SELECT action, resource_type, resource_id, source, changes FROM audit_events WHERE action NOT LIKE 'organization.created' ORDER BY occurred_at, rowid`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []auditRow
	for rows.Next() {
		var r auditRow
		var raw *string
		if err := rows.Scan(&r.Action, &r.ResourceType, &r.ResourceID, &r.Source, &raw); err != nil {
			e.t.Fatal(err)
		}
		if raw != nil {
			r.Raw = *raw
			if err := json.Unmarshal([]byte(*raw), &r.Changes); err != nil {
				e.t.Fatal(err)
			}
		}
		out = append(out, r)
	}
	return out
}

func (e *env) auditCount() int { return len(e.audits()) }

func wantField(t *testing.T, err error, field, code string) {
	t.Helper()
	var fe *FieldError
	if !errors.As(err, &fe) || fe.Field != field || fe.Code != code {
		t.Fatalf("got %v, want field error %s/%s", err, field, code)
	}
}

func TestCustomerCreateValidatesAndAudits(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	c, err := e.svc.CreateCustomer(ctx, e.orgA, e.actor, CustomerInput{Name: "  Example Customer ", Notes: " note "})
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "Example Customer" || c.Notes != "note" || c.Version != 1 || c.Archived || c.ActiveProjectCount != 0 {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("x", 101), "a\x07b"} {
		_, err := e.svc.CreateCustomer(ctx, e.orgA, e.actor, CustomerInput{Name: bad})
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != "name" {
			t.Fatalf("name %q: %v", bad, err)
		}
	}
	_, err = e.svc.CreateCustomer(ctx, e.orgA, e.actor, CustomerInput{Name: "x", Notes: strings.Repeat("n", 2001)})
	wantField(t, err, "notes", "invalid")
	if _, err := e.svc.CreateCustomer(ctx, e.orgA, e.actor, CustomerInput{Name: strings.Repeat("é", 100)}); err != nil {
		t.Fatalf("100 runes must pass: %v", err)
	}
	a := e.audits()[0]
	if a.Action != "customer.created" || a.ResourceType != "customer" || a.ResourceID != c.ID || a.Source != "ui" {
		t.Fatalf("%+v", a)
	}
	after := a.Changes["after"].(map[string]any)
	if after["name"] != "Example Customer" || after["notes"] != "note" || len(after) != 2 {
		t.Fatalf("%v", a.Changes)
	}
}

func TestCustomerNamesAreUniqueWhileActive(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	c := e.customer(e.orgA, "Example Customer")
	_, err := e.svc.CreateCustomer(ctx, e.orgA, e.actor, CustomerInput{Name: " EXAMPLE customer "})
	if !errors.Is(err, ErrNameTaken) {
		t.Fatalf("got %v", err)
	}
	e.customer(e.orgB, "Example Customer") // another organization may reuse it
	if _, err := e.svc.ArchiveCustomer(ctx, e.orgA, c.ID, e.actor, 1, false); err != nil {
		t.Fatal(err)
	}
	c2 := e.customer(e.orgA, "example customer") // archived records don't block a name
	_, err = e.svc.RestoreCustomer(ctx, e.orgA, c.ID, e.actor, 2)
	if !errors.Is(err, ErrNameTaken) {
		t.Fatalf("restore: %v", err)
	}
	_, err = e.svc.UpdateCustomer(ctx, e.orgA, c2.ID, e.actor, 1, CustomerPatch{Name: ptr("Other")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RestoreCustomer(ctx, e.orgA, c.ID, e.actor, 2); err != nil {
		t.Fatalf("restore after rename: %v", err)
	}
}

func TestVersionRulesForUpdates(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	c := e.customer(e.orgA, "Example Customer")
	_, err := e.svc.UpdateCustomer(ctx, e.orgA, c.ID, e.actor, 7, CustomerPatch{Name: ptr("New")})
	if !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("got %v", err)
	}
	got, err := e.svc.UpdateCustomer(ctx, e.orgA, c.ID, e.actor, 1, CustomerPatch{Name: ptr("Renamed"), Notes: ptr("n")})
	if err != nil || got.Version != 2 || got.Name != "Renamed" || got.UpdatedAt <= c.UpdatedAt {
		t.Fatalf("%+v %v", got, err)
	}
	before := e.auditCount()
	// No change: stays at version 2, no audit.
	same, err := e.svc.UpdateCustomer(ctx, e.orgA, c.ID, e.actor, 2, CustomerPatch{Name: ptr("Renamed")})
	if err != nil || same.Version != 2 || e.auditCount() != before {
		t.Fatalf("%+v %v", same, err)
	}
	// A no-op still needs the matching version.
	if _, err := e.svc.UpdateCustomer(ctx, e.orgA, c.ID, e.actor, 1, CustomerPatch{}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("got %v", err)
	}
	// Audit holds only changed fields.
	last := e.audits()[before-1]
	if last.Action != "customer.updated" {
		t.Fatalf("%+v", last)
	}
	b, a := last.Changes["before"].(map[string]any), last.Changes["after"].(map[string]any)
	if b["name"] != "Example Customer" || a["name"] != "Renamed" || a["notes"] != "n" || len(a) != 2 {
		t.Fatalf("%v", last.Changes)
	}
	// Archived records are frozen after the version check.
	if _, err := e.svc.ArchiveCustomer(ctx, e.orgA, c.ID, e.actor, 2, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateCustomer(ctx, e.orgA, c.ID, e.actor, 3, CustomerPatch{Name: ptr("x")}); !errors.Is(err, ErrCustomerArchived) {
		t.Fatalf("got %v", err)
	}
	if _, err := e.svc.UpdateCustomer(ctx, e.orgA, c.ID, e.actor, 1, CustomerPatch{Name: ptr("x")}); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("version check comes first: %v", err)
	}
	// Archive twice and restore an active record are no-ops.
	n := e.auditCount()
	if again, err := e.svc.ArchiveCustomer(ctx, e.orgA, c.ID, e.actor, 3, false); err != nil || again.Version != 3 || e.auditCount() != n {
		t.Fatalf("%+v %v", again, err)
	}
	r, err := e.svc.RestoreCustomer(ctx, e.orgA, c.ID, e.actor, 3)
	if err != nil || r.Version != 4 || r.Archived {
		t.Fatalf("%+v %v", r, err)
	}
	if again, err := e.svc.RestoreCustomer(ctx, e.orgA, c.ID, e.actor, 4); err != nil || again.Version != 4 {
		t.Fatalf("%+v %v", again, err)
	}
}

func TestOtherOrganizationsRecordsAreNotFound(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	c := e.customer(e.orgA, "Example Customer")
	if _, err := e.svc.GetCustomer(ctx, e.orgB, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateCustomer(ctx, e.orgB, c.ID, e.actor, 1, CustomerPatch{Name: ptr("x")}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := e.svc.ArchiveCustomer(ctx, e.orgB, c.ID, e.actor, 1, false); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// A body reference to another organization's customer is unavailable.
	_, err := e.svc.CreateProject(ctx, e.orgB, e.actor, ProjectInput{Name: "P", CustomerID: &c.ID})
	wantField(t, err, "customer_id", "unavailable")
	p := e.project(e.orgA, "P", &c.ID)
	_, err = e.svc.CreateRoute(ctx, e.orgB, e.actor, RouteInput{Name: "R", Origin: "A", Destination: "B", DistanceMeters: ptr(int64(5)), DefaultProjectID: &p.ID})
	wantField(t, err, "default_project_id", "unavailable")
	wt := e.workType(e.orgA, "Development")
	if _, err := e.svc.SetRule(ctx, e.orgB, p.ID, wt.ID, e.actor, 1, Opt[bool]{Set: true, Value: true}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := e.svc.SetRule(ctx, e.orgA, p.ID, "0193c1d0-9999-7aaa-8bbb-000000000999", e.actor, 1, Opt[bool]{Set: true, Value: true}); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestArchiveCustomerCascade(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	c := e.customer(e.orgA, "Example Customer")
	p1 := e.project(e.orgA, "Website maintenance", &c.ID)
	p2 := e.project(e.orgA, "Support", &c.ID)
	if got, _ := e.svc.GetCustomer(ctx, e.orgA, c.ID); got.ActiveProjectCount != 2 {
		t.Fatalf("%+v", got)
	}
	if _, err := e.svc.ArchiveCustomer(ctx, e.orgA, c.ID, e.actor, 1, false); !errors.Is(err, ErrCustomerHasActiveProjects) {
		t.Fatalf("got %v", err)
	}
	if got, _ := e.svc.GetCustomer(ctx, e.orgA, c.ID); got.Archived || got.Version != 1 {
		t.Fatal("nothing may change on refusal")
	}
	got, err := e.svc.ArchiveCustomer(ctx, e.orgA, c.ID, e.actor, 1, true)
	if err != nil || !got.Archived || got.Version != 2 || got.ActiveProjectCount != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, id := range []string{p1.ID, p2.ID} {
		p, _ := e.svc.GetProject(ctx, e.orgA, id)
		if !p.Archived || p.Version != 2 {
			t.Fatalf("%+v", p)
		}
	}
	counts := map[string]int{}
	for _, a := range e.audits() {
		counts[a.Action]++
	}
	if counts["customer.archived"] != 1 || counts["project.archived"] != 2 {
		t.Fatalf("%v", counts)
	}
	// Restoring the customer doesn't restore its projects.
	if _, err := e.svc.RestoreCustomer(ctx, e.orgA, c.ID, e.actor, 2); err != nil {
		t.Fatal(err)
	}
	if p, _ := e.svc.GetProject(ctx, e.orgA, p1.ID); !p.Archived {
		t.Fatal("project must stay archived")
	}
}

func TestProjectDefaultsAndUniqueness(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	c1, c2 := e.customer(e.orgA, "One"), e.customer(e.orgA, "Two")
	p := e.project(e.orgA, "Maintenance", &c1.ID)
	if !p.TimeBillableDefault || !p.MileageBillableDefault || p.Customer == nil || p.Customer.Name != "One" {
		t.Fatalf("%+v", p)
	}
	internal := e.project(e.orgA, "Internal administration", nil)
	if internal.TimeBillableDefault || internal.MileageBillableDefault || internal.Customer != nil {
		t.Fatalf("%+v", internal)
	}
	off := false
	custOff, err := e.svc.CreateProject(ctx, e.orgA, e.actor, ProjectInput{Name: "Off", CustomerID: &c1.ID, TimeBillableDefault: &off})
	if err != nil || custOff.TimeBillableDefault || !custOff.MileageBillableDefault {
		t.Fatalf("%+v %v", custOff, err)
	}
	// Same name under another customer or as an internal project is fine.
	e.project(e.orgA, "maintenance", &c2.ID)
	e.project(e.orgA, "MAINTENANCE", nil)
	if _, err := e.svc.CreateProject(ctx, e.orgA, e.actor, ProjectInput{Name: "maintenance", CustomerID: &c1.ID}); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("got %v", err)
	}
	if _, err := e.svc.CreateProject(ctx, e.orgA, e.actor, ProjectInput{Name: "Maintenance"}); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("internal group: %v", err)
	}
	// Moving a project into a group with the same name collides.
	if _, err := e.svc.UpdateProject(ctx, e.orgA, p.ID, e.actor, 1, ProjectPatch{CustomerID: Opt[string]{Set: true, Null: true}}); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("got %v", err)
	}
	// Change, clear and set the customer.
	moved, err := e.svc.UpdateProject(ctx, e.orgA, internal.ID, e.actor, 1, ProjectPatch{CustomerID: Opt[string]{Set: true, Value: c2.ID}})
	if err != nil || moved.Customer == nil || moved.Customer.ID != c2.ID || moved.Version != 2 {
		t.Fatalf("%+v %v", moved, err)
	}
	_, err = e.svc.UpdateProject(ctx, e.orgA, internal.ID, e.actor, 2, ProjectPatch{CustomerID: Opt[string]{Set: true, Value: "0193c1d0-9999-7aaa-8bbb-000000000999"}})
	wantField(t, err, "customer_id", "unavailable")
	last := e.audits()
	ch := last[len(last)-1].Changes
	if last[len(last)-1].Action != "project.updated" || ch["after"].(map[string]any)["customer_id"] != c2.ID || ch["before"].(map[string]any)["customer_id"] != nil {
		t.Fatalf("%+v", last[len(last)-1])
	}
	if _, ok := ch["after"].(map[string]any)["name_key"]; ok {
		t.Fatal("name_key must never be audited")
	}
	// An archived customer is unavailable.
	if _, err := e.svc.ArchiveCustomer(ctx, e.orgA, c1.ID, e.actor, 1, true); err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.CreateProject(ctx, e.orgA, e.actor, ProjectInput{Name: "New", CustomerID: &c1.ID})
	wantField(t, err, "customer_id", "unavailable")
}

func TestRestoreProjectChecks(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	c := e.customer(e.orgA, "One")
	p := e.project(e.orgA, "Maintenance", &c.ID)
	if _, err := e.svc.ArchiveCustomer(ctx, e.orgA, c.ID, e.actor, 1, true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.RestoreProject(ctx, e.orgA, p.ID, e.actor, 2); !errors.Is(err, ErrCustomerArchived) {
		t.Fatalf("got %v", err)
	}
	if _, err := e.svc.RestoreCustomer(ctx, e.orgA, c.ID, e.actor, 2); err != nil {
		t.Fatal(err)
	}
	e.project(e.orgA, "maintenance", &c.ID) // takes the name while the project is archived
	if _, err := e.svc.RestoreProject(ctx, e.orgA, p.ID, e.actor, 2); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("got %v", err)
	}
	if _, err := e.svc.UpdateProject(ctx, e.orgA, p.ID, e.actor, 2, ProjectPatch{Name: ptr("x")}); !errors.Is(err, ErrProjectArchived) {
		t.Fatalf("got %v", err)
	}
}

func TestWorkTypes(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	w := e.workType(e.orgA, "Development")
	if _, err := e.svc.CreateWorkType(ctx, e.orgA, e.actor, WorkTypeInput{Name: "development"}); !errors.Is(err, ErrNameTaken) {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateWorkType(ctx, e.orgA, e.actor, WorkTypeInput{Name: "X", Description: strings.Repeat("d", 2001)}); err == nil {
		t.Fatal("description limit")
	}
	got, err := e.svc.UpdateWorkType(ctx, e.orgA, w.ID, e.actor, 1, WorkTypePatch{Description: ptr("Writing code")})
	if err != nil || got.Description != "Writing code" || got.Version != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := e.svc.ArchiveWorkType(ctx, e.orgA, w.ID, e.actor, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateWorkType(ctx, e.orgA, w.ID, e.actor, 3, WorkTypePatch{Name: ptr("x")}); !errors.Is(err, ErrWorkTypeArchived) {
		t.Fatal(err)
	}
	if items, _, _ := e.svc.ListWorkTypes(ctx, e.orgA, ListParams{}); len(items) != 0 {
		t.Fatalf("%+v", items)
	}
	if items, _, _ := e.svc.ListWorkTypes(ctx, e.orgA, ListParams{Status: StatusArchived}); len(items) != 1 {
		t.Fatalf("%+v", items)
	}
}

func TestRules(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	c := e.customer(e.orgA, "One")
	p := e.project(e.orgA, "Website maintenance", &c.ID)
	dev, meet := e.workType(e.orgA, "Development"), e.workType(e.orgA, "Meetings")
	e.workType(e.orgB, "Other organization")
	rules, err := e.svc.ListRules(ctx, e.orgA, p.ID)
	if err != nil || rules.ProjectVersion != 1 || len(rules.Items) != 2 || rules.Items[0].WorkType.Name != "Development" ||
		rules.Items[0].Override != nil || !rules.Items[0].EffectiveBillable {
		t.Fatalf("%+v %v", rules, err)
	}
	if _, err := e.svc.SetRule(ctx, e.orgA, p.ID, meet.ID, e.actor, 1, Opt[bool]{}); err == nil {
		t.Fatal("billable is required")
	} else {
		wantField(t, err, "billable", "required")
	}
	if _, err := e.svc.SetRule(ctx, e.orgA, p.ID, meet.ID, e.actor, 5, Opt[bool]{Set: true, Value: false}); !errors.Is(err, ErrVersionConflict) {
		t.Fatal(err)
	}
	rules, err = e.svc.SetRule(ctx, e.orgA, p.ID, meet.ID, e.actor, 1, Opt[bool]{Set: true, Value: false})
	if err != nil || rules.ProjectVersion != 2 || rules.Items[1].Override == nil || *rules.Items[1].Override || rules.Items[1].EffectiveBillable {
		t.Fatalf("%+v %v", rules, err)
	}
	a := e.audits()
	last := a[len(a)-1]
	if last.Action != "project.work_type_rule_set" || last.ResourceType != "project" || last.ResourceID != p.ID ||
		last.Changes["work_type_id"] != meet.ID || last.Changes["before"] != nil || last.Changes["after"] != false {
		t.Fatalf("%+v", last)
	}
	n := e.auditCount()
	// Same value again is a no-op, and so is clearing a missing rule.
	same, err := e.svc.SetRule(ctx, e.orgA, p.ID, meet.ID, e.actor, 2, Opt[bool]{Set: true, Value: false})
	if err != nil || same.ProjectVersion != 2 || e.auditCount() != n {
		t.Fatalf("%+v %v", same, err)
	}
	same, err = e.svc.SetRule(ctx, e.orgA, p.ID, dev.ID, e.actor, 2, Opt[bool]{Set: true, Null: true})
	if err != nil || same.ProjectVersion != 2 || e.auditCount() != n {
		t.Fatalf("%+v %v", same, err)
	}
	// An archived work type keeps its rule, can't get a new one, and can be cleared.
	if _, err := e.svc.ArchiveWorkType(ctx, e.orgA, meet.ID, e.actor, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ArchiveWorkType(ctx, e.orgA, dev.ID, e.actor, 1); err != nil {
		t.Fatal(err)
	}
	rules, _ = e.svc.ListRules(ctx, e.orgA, p.ID)
	if len(rules.Items) != 1 || rules.Items[0].WorkType.ID != meet.ID || !rules.Items[0].WorkType.Archived {
		t.Fatalf("%+v", rules)
	}
	_, err = e.svc.SetRule(ctx, e.orgA, p.ID, dev.ID, e.actor, 2, Opt[bool]{Set: true, Value: true})
	wantField(t, err, "billable", "unavailable")
	// An archived project: set is refused, clear is allowed.
	if _, err := e.svc.ArchiveProject(ctx, e.orgA, p.ID, e.actor, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.SetRule(ctx, e.orgA, p.ID, meet.ID, e.actor, 3, Opt[bool]{Set: true, Value: true}); !errors.Is(err, ErrProjectArchived) {
		t.Fatal(err)
	}
	rules, err = e.svc.SetRule(ctx, e.orgA, p.ID, meet.ID, e.actor, 3, Opt[bool]{Set: true, Null: true})
	if err != nil || rules.ProjectVersion != 4 || len(rules.Items) != 0 {
		t.Fatalf("%+v %v", rules, err)
	}
	a = e.audits()
	if last := a[len(a)-1]; last.Action != "project.work_type_rule_cleared" || last.Changes["before"] != false || last.Changes["after"] != nil {
		t.Fatalf("%+v", last)
	}
}

func TestRoutes(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	c := e.customer(e.orgA, "One")
	p := e.project(e.orgA, "Website maintenance", &c.ID)
	in := RouteInput{Name: "Office – Example Customer", Origin: "Office", Destination: "Example Customer", DistanceMeters: ptr(int64(32500)), DefaultProjectID: &p.ID}
	r, err := e.svc.CreateRoute(ctx, e.orgA, e.actor, in)
	if err != nil || r.DefaultProject == nil || r.DefaultProject.Name != "Website maintenance" || r.DistanceMeters != 32500 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, m := range []int64{0, -1, 2_000_001} {
		bad := in
		bad.Name, bad.DistanceMeters = "Other", ptr(m)
		_, err := e.svc.CreateRoute(ctx, e.orgA, e.actor, bad)
		wantField(t, err, "distance_meters", "invalid")
	}
	edge := in
	edge.Name, edge.DistanceMeters, edge.DefaultProjectID = "Edge", ptr(int64(2_000_000)), nil
	if _, err := e.svc.CreateRoute(ctx, e.orgA, e.actor, edge); err != nil {
		t.Fatal(err)
	}
	dup := in
	dup.Name = "OFFICE – example customer"
	if _, err := e.svc.CreateRoute(ctx, e.orgA, e.actor, dup); !errors.Is(err, ErrNameTaken) {
		t.Fatal(err)
	}
	missing := in
	missing.Name, missing.DistanceMeters = "No distance", nil
	_, err = e.svc.CreateRoute(ctx, e.orgA, e.actor, missing)
	wantField(t, err, "distance_meters", "required")
	// The default project may be archived later and stays visible.
	if _, err := e.svc.ArchiveProject(ctx, e.orgA, p.ID, e.actor, 1); err != nil {
		t.Fatal(err)
	}
	got, _ := e.svc.GetRoute(ctx, e.orgA, r.ID)
	if got.DefaultProject == nil || !got.DefaultProject.Archived {
		t.Fatalf("%+v", got)
	}
	// Re-sending the unchanged archived default is accepted; choosing it anew isn't.
	upd, err := e.svc.UpdateRoute(ctx, e.orgA, r.ID, e.actor, 1, RoutePatch{Origin: ptr("HQ"), DefaultProjectID: Opt[string]{Set: true, Value: p.ID}})
	if err != nil || upd.Origin != "HQ" || upd.Version != 2 {
		t.Fatalf("%+v %v", upd, err)
	}
	routes, _, _ := e.svc.ListRoutes(ctx, e.orgA, ListParams{})
	var edgeID string
	for _, x := range routes {
		if x.Name == "Edge" {
			edgeID = x.ID
		}
	}
	_, err = e.svc.UpdateRoute(ctx, e.orgA, edgeID, e.actor, 1, RoutePatch{DefaultProjectID: Opt[string]{Set: true, Value: p.ID}})
	wantField(t, err, "default_project_id", "unavailable")
	cleared, err := e.svc.UpdateRoute(ctx, e.orgA, r.ID, e.actor, 2, RoutePatch{DefaultProjectID: Opt[string]{Set: true, Null: true}})
	if err != nil || cleared.DefaultProject != nil {
		t.Fatalf("%+v %v", cleared, err)
	}
	if _, err := e.svc.ArchiveRoute(ctx, e.orgA, r.ID, e.actor, 3); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateRoute(ctx, e.orgA, r.ID, e.actor, 4, RoutePatch{Name: ptr("x")}); !errors.Is(err, ErrRouteArchived) {
		t.Fatal(err)
	}
	a := e.audits()
	var routeEvents []string
	for _, x := range a {
		if x.ResourceType == "route" {
			routeEvents = append(routeEvents, x.Action)
		}
	}
	if strings.Join(routeEvents, ",") != "route.created,route.created,route.updated,route.updated,route.archived" {
		t.Fatalf("%v", routeEvents)
	}
}

func TestListFilteringAndPagination(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	names := []string{"Delta", "alpha", "Charlie", "Bravo"}
	var ids []string
	for _, n := range names {
		ids = append(ids, e.customer(e.orgA, n).ID)
	}
	e.customer(e.orgB, "Elsewhere")
	if _, err := e.svc.ArchiveCustomer(ctx, e.orgA, ids[3], e.actor, 1, false); err != nil {
		t.Fatal(err)
	}
	items, next, err := e.svc.ListCustomers(ctx, e.orgA, ListParams{Limit: 2})
	if err != nil || next == nil || *next != 2 || len(items) != 2 || items[0].Name != "alpha" || items[1].Name != "Charlie" {
		t.Fatalf("%+v %v %v", items, next, err)
	}
	items, next, _ = e.svc.ListCustomers(ctx, e.orgA, ListParams{Limit: 2, Offset: 2})
	if next != nil || len(items) != 1 || items[0].Name != "Delta" {
		t.Fatalf("%+v %v", items, next)
	}
	if items, _, _ = e.svc.ListCustomers(ctx, e.orgA, ListParams{Status: StatusAll}); len(items) != 4 {
		t.Fatalf("%+v", items)
	}
	if items, _, _ = e.svc.ListCustomers(ctx, e.orgA, ListParams{Status: StatusArchived}); len(items) != 1 || !items[0].Archived {
		t.Fatalf("%+v", items)
	}
	// Exactly limit rows: no next page.
	if _, next, _ = e.svc.ListCustomers(ctx, e.orgA, ListParams{Limit: 3}); next != nil {
		t.Fatalf("%v", *next)
	}
	// Projects filter by customer and internal.
	c := e.customer(e.orgA, "Zed")
	e.project(e.orgA, "Customer project", &c.ID)
	e.project(e.orgA, "Internal", nil)
	if items, _, _ := e.svc.ListProjects(ctx, e.orgA, ProjectListParams{Customer: "none"}); len(items) != 1 || items[0].Name != "Internal" {
		t.Fatalf("%+v", items)
	}
	if items, _, _ := e.svc.ListProjects(ctx, e.orgA, ProjectListParams{Customer: c.ID}); len(items) != 1 || items[0].Name != "Customer project" {
		t.Fatalf("%+v", items)
	}
	if items, _, _ := e.svc.ListProjects(ctx, e.orgB, ProjectListParams{Customer: c.ID}); len(items) != 0 {
		t.Fatalf("%+v", items)
	}
}

func TestOrganizationTimezone(t *testing.T) {
	e, ctx := newEnv(t), context.Background()
	tz := "Europe/London"
	o, err := e.svc.UpdateOrganizationTimezone(ctx, e.orgA, e.actor, 1, &tz)
	if err != nil || o.Timezone != tz || o.Version != 2 {
		t.Fatalf("%+v %v", o, err)
	}
	a := e.audits()[0]
	if a.Action != "organization.updated" || a.ResourceType != "organization" || a.ResourceID != e.orgA ||
		a.Changes["before"].(map[string]any)["timezone"] != "Europe/Amsterdam" || a.Changes["after"].(map[string]any)["timezone"] != tz {
		t.Fatalf("%+v", a)
	}
	if _, err := e.svc.UpdateOrganizationTimezone(ctx, e.orgA, e.actor, 1, &tz); !errors.Is(err, ErrVersionConflict) {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "Local", "Mars/Base"} {
		_, err := e.svc.UpdateOrganizationTimezone(ctx, e.orgA, e.actor, 2, &bad)
		wantField(t, err, "timezone", "invalid")
	}
	for _, same := range []*string{nil, &tz} {
		o, err := e.svc.UpdateOrganizationTimezone(ctx, e.orgA, e.actor, 2, same)
		if err != nil || o.Version != 2 || e.auditCount() != 1 {
			t.Fatalf("%+v %v", o, err)
		}
	}
}

func TestProjectWithEntriesKeepsItsCustomer(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	first, other := e.customer(e.orgA, "First"), e.customer(e.orgA, "Other")
	wt := e.workType(e.orgA, "Dev")
	timed, driven := e.project(e.orgA, "Timed", &first.ID), e.project(e.orgA, "Driven", nil)
	for _, stmt := range []string{
		"INSERT INTO organization_memberships (organization_id, user_id, created_at) VALUES ('" + e.orgA + "', 'u1', 'x')",
		"INSERT INTO time_entries (id, organization_id, user_id, project_id, work_type_id, work_date, duration_minutes, description, search_key, is_billable, created_at, created_by, created_source, updated_at, updated_by, updated_source) " +
			"VALUES ('t1', '" + e.orgA + "', 'u1', '" + timed.ID + "', '" + wt.ID + "', '2027-01-15', 1, 'd', 'd', 1, 'x', 'u1', 'ui', 'x', 'u1', 'ui')",
		"INSERT INTO mileage_entries (id, organization_id, user_id, project_id, work_date, distance_meters, origin, destination, return_trip, purpose, search_key, is_billable, deleted_at, deleted_by, created_at, created_by, created_source, updated_at, updated_by, updated_source) " +
			"VALUES ('m1', '" + e.orgA + "', 'u1', '" + driven.ID + "', '2027-01-15', 1, 'a', 'b', 0, 'p', 'p', 1, 'x', 'u1', 'x', 'u1', 'ui', 'x', 'u1', 'ui')",
	} {
		if _, err := e.db.SQL().Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	_, err := e.svc.ArchiveCustomer(ctx, e.orgA, other.ID, e.actor, other.Version, false)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		id   string
		sent Opt[string]
	}{
		"time entry, archived new customer": {timed.ID, Opt[string]{Set: true, Value: other.ID}},
		"time entry, to internal":           {timed.ID, Opt[string]{Set: true, Null: true}},
		"deleted mileage entry":             {driven.ID, Opt[string]{Set: true, Value: first.ID}},
	} {
		if _, err := e.svc.UpdateProject(ctx, e.orgA, tc.id, e.actor, 1, ProjectPatch{CustomerID: tc.sent}); !errors.Is(err, ErrProjectHasEntries) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := e.svc.UpdateProject(ctx, e.orgA, timed.ID, e.actor, 9, ProjectPatch{CustomerID: Opt[string]{Set: true, Null: true}}); !errors.Is(err, ErrVersionConflict) {
		t.Errorf("version first: %v", err)
	}
	// The same customer, a new name and new defaults stay allowed.
	name, off := "Renamed", false
	got, err := e.svc.UpdateProject(ctx, e.orgA, timed.ID, e.actor, 1, ProjectPatch{Name: &name, TimeBillableDefault: &off, CustomerID: Opt[string]{Set: true, Value: first.ID}})
	if err != nil || got.Name != name || got.TimeBillableDefault {
		t.Fatalf("%+v %v", got, err)
	}
}
