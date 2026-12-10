package admin

import (
	"context"
	"database/sql"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/entries"
)

var ctx = context.Background()

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func set[T any](v T) catalog.Opt[T] { return catalog.Opt[T]{Set: true, Value: v} }

func exec(t *testing.T, s *Service, query string, args ...any) {
	t.Helper()
	if _, err := s.DB.SQL().Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

// twoOrgs fills "example" and "sample" with one row of every kind of data.
func twoOrgs(t *testing.T) (*Service, map[string]string) {
	t.Helper()
	auth.SetHashParams(auth.HashParams{Time: 1, MemoryKiB: 64, Threads: 1})
	db := must[*database.DB](t)(database.Open(ctx, t.TempDir()))
	t.Cleanup(func() { _ = db.Close() })
	s := New(db)
	if _, err := s.CreateUser(ctx, "alice", "Alice Example", "correct-horse-example-1"); err != nil {
		t.Fatal(err)
	}
	var user string
	if err := db.SQL().QueryRow("SELECT id FROM users").Scan(&user); err != nil {
		t.Fatal(err)
	}
	cat, ent := &catalog.Service{DB: db}, &entries.Service{DB: db}
	actor := catalog.Actor{UserID: user, Source: "ui"}
	ids := map[string]string{}
	for _, slug := range []string{"example", "sample"} {
		if err := s.CreateOrg(ctx, "Name "+slug, slug, "Europe/Amsterdam"); err != nil {
			t.Fatal(err)
		}
		if _, err := s.AddMember(ctx, slug, "alice"); err != nil {
			t.Fatal(err)
		}
		var org string
		if err := db.SQL().QueryRow("SELECT id FROM organizations WHERE slug = ?", slug).Scan(&org); err != nil {
			t.Fatal(err)
		}
		ids[slug] = org
		customer := must[catalog.Customer](t)(cat.CreateCustomer(ctx, org, actor, catalog.CustomerInput{Name: "Customer"}))
		workType := must[catalog.WorkType](t)(cat.CreateWorkType(ctx, org, actor, catalog.WorkTypeInput{Name: "Work"}))
		yes := true
		project := must[catalog.Project](t)(cat.CreateProject(ctx, org, actor, catalog.ProjectInput{
			Name: "Project", CustomerID: &customer.ID, TimeBillableDefault: &yes, MileageBillableDefault: &yes}))
		must[catalog.Rules](t)(cat.SetRule(ctx, org, project.ID, workType.ID, actor, project.Version, set(false)))
		meters := int64(1000)
		must[catalog.Route](t)(cat.CreateRoute(ctx, org, actor, catalog.RouteInput{
			Name: "Route", Origin: "Here", Destination: "There", DistanceMeters: &meters, DefaultProjectID: &project.ID}))
		if _, _, err := ent.CreateTime(ctx, entries.Org{ID: org, Timezone: "Europe/Amsterdam"}, actor, entries.TimeFields{
			UserID: set(user), ProjectID: set(project.ID), WorkTypeID: set(workType.ID), WorkDate: set("2027-01-04"),
			DurationMinutes: set(int64(60)), Description: set("Synthetic work")}, nil); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ent.CreateMileage(ctx, org, actor, entries.MileageCreate{MileageFields: entries.MileageFields{
			UserID: set(user), ProjectID: set(project.ID), WorkDate: set("2027-01-04"), DistanceMeters: set(meters),
			Origin: set("Here"), Destination: set("There"), Purpose: set("Synthetic trip")}}, nil); err != nil {
			t.Fatal(err)
		}
		exec(t, s, `INSERT INTO idempotency_keys VALUES (?, ?, 'op', 'key', 'digest', 201, '{}', '2027-01-04T00:00:00.000Z')`, org, user)
		exec(t, s, `INSERT INTO api_tokens (id, organization_id, user_id, label, preset, token_digest, token_hint, created_at, expires_at)
			VALUES (?, ?, ?, 'Agent', 'agent', ?, 'tkr_abcd', '2027-01-04T00:00:00.000Z', '2027-04-04T00:00:00.000Z')`, "token-"+slug, org, user, "digest-"+slug)
		exec(t, s, `INSERT INTO annual_hours_targets (organization_id, user_id, year, target_minutes, created_at, created_by, updated_at, updated_by)
			VALUES (?, ?, 2027, 60000, '2027-01-04T00:00:00.000Z', ?, '2027-01-04T00:00:00.000Z', ?)`, org, user, user, user)
		exec(t, s, `INSERT INTO audit_events (id, occurred_at, organization_id, actor_kind, actor_user_id, source, action, resource_type, token_id)
			VALUES (?, '2027-01-04T00:00:00.000Z', ?, 'user', ?, 'api', 'time_entry.updated', 'time_entry', ?)`, "event-"+slug, org, user, "token-"+slug)
	}
	return s, ids
}

var orgTables = []string{"annual_hours_targets", "api_tokens", "audit_events", "customers", "idempotency_keys", "mileage_entries", "organization_memberships",
	"project_work_type_rules", "projects", "routes", "time_entries", "work_types"}

// rowsOf counts an organization's rows per table.
func rowsOf(t *testing.T, s *Service, org string) map[string]int {
	t.Helper()
	out := map[string]int{}
	for _, table := range orgTables {
		var n int
		if err := s.DB.SQL().QueryRow("SELECT count(*) FROM "+table+" WHERE organization_id = ?", org).Scan(&n); err != nil {
			t.Fatal(err)
		}
		out[table] = n
	}
	return out
}

func triggers(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query("SELECT sql FROM sqlite_master WHERE type = 'trigger' ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func wantError(t *testing.T, err error, prefix string) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), prefix) {
		t.Errorf("error %v, want prefix %q", err, prefix)
	}
}

func TestBackupAuditFailureKeepsTheFile(t *testing.T) {
	s, _ := twoOrgs(t)
	exec(t, s, "CREATE TRIGGER injected BEFORE INSERT ON audit_events BEGIN SELECT RAISE(ABORT, 'injected'); END")
	out := filepath.Join(t.TempDir(), "b.sqlite")
	_, err := s.Backup(ctx, out)
	wantError(t, err, "backup written to "+out+" but the audit event failed: ")
	if _, err := os.Stat(out); err != nil {
		t.Error(err)
	}
}

func TestOrgDelete(t *testing.T) {
	s, ids := twoOrgs(t)
	_, err := s.OrgDeletePlan(ctx, "nope")
	wantError(t, err, "no organization nope")
	_, err = s.OrgDeletePlan(ctx, "example")
	wantError(t, err, "archive the organization first with: timekeepr org archive example")
	if _, err := s.SetArchived(ctx, "example", true); err != nil {
		t.Fatal(err)
	}
	plan := must[Plan](t)(s.OrgDeletePlan(ctx, "example"))
	before := rowsOf(t, s, ids["example"])
	other := rowsOf(t, s, ids["sample"])
	wantCounts := map[string]int64{"customers": 1, "projects": 1, "work_types": 1, "routes": 1, "time_entries": 1,
		"mileage_entries": 1, "memberships": 1, "api_tokens": 1, "annual_hours_targets": 1, "audit_events": int64(before["audit_events"])}
	if plan.OrgID != ids["example"] || plan.Name != "Name example" || plan.Slug != "example" || !maps.Equal(plan.Counts, wantCounts) {
		t.Fatalf("%+v", plan)
	}

	// A backup without the organization is not the one asked for.
	file := filepath.Join(t.TempDir(), "before-delete.sqlite")
	missing := plan
	missing.OrgID = "gone"
	_, err = s.BackupForDelete(ctx, missing, file)
	wantError(t, err, "the backup does not contain organization example")
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Errorf("file kept: %v", err)
	}
	if _, err := s.BackupForDelete(ctx, plan, file); err != nil {
		t.Fatal(err)
	}

	// A failure right after the trigger drop rolls back everything.
	fresh := triggers(t, s.DB.SQL())
	exec(t, s, "CREATE TRIGGER injected BEFORE DELETE ON audit_events BEGIN SELECT RAISE(ABORT, 'injected'); END")
	err = s.DeleteOrg(ctx, plan, file)
	if err == nil || !strings.Contains(err.Error(), "injected") {
		t.Fatalf("error %v", err)
	}
	exec(t, s, "DROP TRIGGER injected")
	if got := triggers(t, s.DB.SQL()); !slices.Equal(got, fresh) {
		t.Errorf("triggers after rollback: %q", got)
	}
	if got := rowsOf(t, s, ids["example"]); !maps.Equal(got, before) {
		t.Errorf("rows after rollback: %v", got)
	}

	// Anything that changed since the plan is not in the confirmed summary.
	stale := plan
	stale.Counts = maps.Clone(plan.Counts)
	stale.Counts["audit_events"]--
	wantError(t, s.DeleteOrg(ctx, stale, file), "organization example changed meanwhile; run the command again")
	if _, err := s.SetArchived(ctx, "example", false); err != nil {
		t.Fatal(err)
	}
	wantError(t, s.DeleteOrg(ctx, plan, file), "archive the organization first")
	if _, err := s.SetArchived(ctx, "example", true); err != nil {
		t.Fatal(err)
	}
	plan = must[Plan](t)(s.OrgDeletePlan(ctx, "example"))

	var users int
	if err := s.DB.SQL().QueryRow("SELECT count(*) FROM users").Scan(&users); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteOrg(ctx, plan, file); err != nil {
		t.Fatal(err)
	}
	for table, n := range rowsOf(t, s, ids["example"]) {
		if n != 0 {
			t.Errorf("%d rows left in %s", n, table)
		}
	}
	if got := rowsOf(t, s, ids["sample"]); !maps.Equal(got, other) {
		t.Errorf("the other organization changed: %v, was %v", got, other)
	}
	// Every table with an organization_id column is covered above.
	var tables string
	if err := s.DB.SQL().QueryRow(`SELECT group_concat(m.name, ',' ORDER BY m.name) FROM sqlite_master m
		JOIN pragma_table_info(m.name) c ON c.name = 'organization_id' WHERE m.type = 'table'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != strings.Join(orgTables, ",") {
		t.Errorf("organization tables %s", tables)
	}
	var orgs, left, events int
	var changes, orgColumn sql.NullString
	if err := s.DB.SQL().QueryRow("SELECT count(*) FROM organizations WHERE id = ?", ids["example"]).Scan(&orgs); err != nil || orgs != 0 {
		t.Error("organization row", orgs, err)
	}
	if err := s.DB.SQL().QueryRow("SELECT count(*) FROM users").Scan(&left); err != nil || left != users {
		t.Error("users", left, err)
	}
	if err := s.DB.SQL().QueryRow(`SELECT count(*), max(changes), max(organization_id) FROM audit_events
		WHERE action = 'organization.deleted' AND actor_kind = 'operator' AND source = 'cli'
		AND resource_type = 'organization' AND resource_id = ?`, ids["example"]).Scan(&events, &changes, &orgColumn); err != nil {
		t.Fatal(err)
	}
	n := plan.Counts["audit_events"]
	want := `{"backup":"before-delete.sqlite","counts":{"annual_hours_targets":1,"api_tokens":1,"audit_events":` + strconv.FormatInt(n, 10) +
		`,"customers":1,"memberships":1,"mileage_entries":1,"projects":1,"routes":1,"time_entries":1,"work_types":1},"name":"Name example","slug":"example"}`
	if events != 1 || orgColumn.Valid || changes.String != want {
		t.Errorf("event %d %v %s", events, orgColumn, changes.String)
	}
	for _, query := range []string{"UPDATE audit_events SET action = 'x'", "DELETE FROM audit_events"} {
		if _, err := s.DB.SQL().Exec(query); err == nil || !strings.Contains(err.Error(), "audit_events is append-only") {
			t.Errorf("%s: %v", query, err)
		}
	}
	migrated := must[*database.DB](t)(database.Open(ctx, t.TempDir()))
	defer migrated.Close()
	if got := triggers(t, s.DB.SQL()); !slices.Equal(got, triggers(t, migrated.SQL())) {
		t.Errorf("triggers differ from a fresh database: %q", got)
	}
	if err := s.CreateOrg(ctx, "Again", "example", "UTC"); err != nil {
		t.Error(err)
	}
}

func TestOrgDeleteWithTokens(t *testing.T) {
	s, ids := twoOrgs(t)
	if _, err := s.SetArchived(ctx, "example", true); err != nil {
		t.Fatal(err)
	}
	plan := must[Plan](t)(s.OrgDeletePlan(ctx, "example"))
	if plan.Counts["api_tokens"] != 1 {
		t.Fatalf("%+v", plan.Counts)
	}
	if err := s.DeleteOrg(ctx, plan, "before-delete.sqlite"); err != nil {
		t.Fatal(err)
	}
	var dangling, kept int
	if err := s.DB.SQL().QueryRow(`SELECT count(*) FROM audit_events
		WHERE token_id IS NOT NULL AND token_id NOT IN (SELECT id FROM api_tokens)`).Scan(&dangling); err != nil || dangling != 0 {
		t.Error("events referencing a deleted token", dangling, err)
	}
	if err := s.DB.SQL().QueryRow("SELECT count(*) FROM api_tokens WHERE organization_id = ?", ids["sample"]).Scan(&kept); err != nil || kept != 1 {
		t.Error("the other organization's tokens", kept, err)
	}
}

func TestOrgDeletePurgesTargets(t *testing.T) {
	s, ids := twoOrgs(t)
	if _, err := s.SetArchived(ctx, "example", true); err != nil {
		t.Fatal(err)
	}
	plan := must[Plan](t)(s.OrgDeletePlan(ctx, "example"))
	if plan.Counts["annual_hours_targets"] != 1 {
		t.Fatalf("%+v", plan.Counts)
	}
	if err := s.DeleteOrg(ctx, plan, "before-delete.sqlite"); err != nil {
		t.Fatal(err)
	}
	for org, want := range map[string]int{ids["example"]: 0, ids["sample"]: 1} {
		var n int
		if err := s.DB.SQL().QueryRow("SELECT count(*) FROM annual_hours_targets WHERE organization_id = ?", org).Scan(&n); err != nil || n != want {
			t.Errorf("%d targets, want %d: %v", n, want, err)
		}
	}
}
