package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/entries"
)

// asTerminal makes the confirmation prompts treat the test input as typed.
func asTerminal(t *testing.T) {
	t.Helper()
	old := isTerminal
	isTerminal = func(io.Reader) bool { return true }
	t.Cleanup(func() { isTerminal = old })
}

var written = regexp.MustCompile(`^backup written to (.+) \(schema version 6, \d+ KB, sha256 [0-9a-f]{64}\)\n$`)

func TestBackupCreateCommand(t *testing.T) {
	empty := t.TempDir()
	out := filepath.Join(t.TempDir(), "b.sqlite")
	expect(t, empty, "", 1, "", "timekeepr: no database in "+empty+"\n", "backup", "create", "--output", out)
	if _, err := os.Stat(filepath.Join(empty, "timekeepr.db")); !os.IsNotExist(err) {
		t.Error("an empty database was created")
	}
	expect(t, empty, "", 2, "", "timekeepr: missing --output\n", "backup", "create")

	dir := t.TempDir()
	mustCLI(t, dir, "", "org", "create", "--name", "Example", "--slug", "example", "--timezone", "UTC")
	got := mustCLI(t, dir, "", "backup", "create", "--output", out)
	if m := written.FindStringSubmatch(got); m == nil || m[1] != out {
		t.Fatalf("%q", got)
	}
	expect(t, dir, "", 1, "", "timekeepr: "+out+" already exists\n", "backup", "create", "--output", out)
	nowhere := filepath.Join(dir, "nowhere", "b.sqlite")
	expect(t, dir, "", 1, "", "timekeepr: directory of "+nowhere+" does not exist\n", "backup", "create", "--output", nowhere)

	ev := events(t, dir)
	last := ev[len(ev)-1]
	want := regexp.MustCompile(`^\{"bytes":\d+,"file":"b\.sqlite","schema_version":6,"sha256":"[0-9a-f]{64}"\}$`)
	if last.actorKind != "operator" || last.source != "cli" || last.action != "instance.backup_created" ||
		last.resourceType != "instance" || last.org != "" || !want.MatchString(last.changes) {
		t.Errorf("%+v", last)
	}

	// Relative paths are resolved and shown absolute.
	work := t.TempDir()
	t.Chdir(work)
	got = mustCLI(t, dir, "", "backup", "create", "--output", "relative.sqlite")
	if m := written.FindStringSubmatch(got); m == nil || m[1] != filepath.Join(work, "relative.sqlite") {
		t.Errorf("%q", got)
	}
}

func TestBackupRestoreCommand(t *testing.T) {
	dir := t.TempDir()
	mustCLI(t, dir, "", "org", "create", "--name", "Sample", "--slug", "sample", "--timezone", "UTC")
	mustCLI(t, dir, "", "org", "create", "--name", "Example", "--slug", "example", "--timezone", "UTC")
	file := filepath.Join(t.TempDir(), "b.sqlite")
	mustCLI(t, dir, "", "backup", "create", "--output", file)
	live := filepath.Join(dir, "timekeepr.db")
	summary := "Restore " + file + " (schema version 6, organizations: example, sample) over " + live + "?\n"

	expect(t, dir, "", 2, "", "timekeepr: missing --input\n", "backup", "restore")
	expect(t, dir, "x", 2, "", "timekeepr: --input - needs --yes\n", "backup", "restore", "--input", "-")
	expect(t, dir, "restore\n", 2, summary, "timekeepr: stdin is not a terminal; use --yes\n", "backup", "restore", "--input", file)
	expect(t, dir, "", 1, "", "timekeepr: "+dir+"/nope does not exist\n", "backup", "restore", "--input", dir+"/nope", "--yes")
	expect(t, dir, "", 1, "", "timekeepr: the input is the current database\n", "backup", "restore", "--input", live, "--yes")

	db, err := database.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	expect(t, dir, "", 1, "", "timekeepr: stop the server before restoring; another TimeKeepr server is using "+dir+"\n",
		"backup", "restore", "--input", file, "--yes")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	asTerminal(t)
	expect(t, dir, "yes\n", 1, summary, "Type restore to continue: timekeepr: restore cancelled\n", "backup", "restore", "--input", file)
	code, out, errs := cliRun(t, dir, "restore\n", "backup", "restore", "--input", file)
	done := regexp.MustCompile(`^` + regexp.QuoteMeta(summary+"restored "+file+"; previous database kept as "+live) +
		`\.before-restore-\d{8}T\d{6}Z; 0 sessions and 0 API tokens revoked\n$`)
	if code != 0 || errs != "Type restore to continue: " || !done.MatchString(out) {
		t.Errorf("%d %q %q", code, out, errs)
	}

	// Relative paths are shown absolute.
	t.Chdir(filepath.Dir(file))
	got := mustCLI(t, t.TempDir(), "", "backup", "restore", "--input", filepath.Base(file), "--yes")
	if !strings.HasPrefix(got, "Restore "+file+" (") || !strings.Contains(got, "\nrestored "+file+";") {
		t.Errorf("%q", got)
	}

	// A new host has no database yet; the backup arrives on stdin.
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	host := filepath.Join(t.TempDir(), "data")
	incoming := filepath.Join(host, "timekeepr.db.incoming")
	expect(t, host, string(raw), 0, "Restore "+incoming+" (schema version 6, organizations: example, sample) over "+
		filepath.Join(host, "timekeepr.db")+"?\nrestored "+incoming+"; no previous database; 0 sessions and 0 API tokens revoked\n", "",
		"backup", "restore", "--input", "-", "--yes")
	if _, err := os.Stat(incoming); !os.IsNotExist(err) {
		t.Error("incoming kept")
	}
}

func TestOrgDeleteCommand(t *testing.T) {
	dir := t.TempDir()
	mustCLI(t, dir, "", "org", "create", "--name", "Example Company", "--slug", "example", "--timezone", "UTC")
	mustCLI(t, dir, pw, "user", "create", "--username", "alice", "--display-name", "Alice", "--password-stdin")
	mustCLI(t, dir, "", "org", "add-user", "example", "alice")
	backups := t.TempDir()
	file := filepath.Join(backups, "before-delete.sqlite")
	del := func(extra ...string) []string { return append([]string{"org", "delete", "example"}, extra...) }

	expect(t, dir, "", 2, "", "timekeepr: missing <slug>\n", "org", "delete", "--backup", file)
	expect(t, dir, "", 1, "", "timekeepr: no organization nope\n", "org", "delete", "nope", "--backup", file)
	expect(t, dir, "", 1, "", "timekeepr: archive the organization first with: timekeepr org archive example\n", del("--backup", file)...)
	mustCLI(t, dir, "", "org", "archive", "example")
	expect(t, dir, "", 2, "", "timekeepr: missing --backup\n", del()...)
	expect(t, dir, "", 2, "", "timekeepr: --confirm does not match example\n", del("--backup", file, "--confirm", "sample")...)
	expect(t, dir, "", 2, "", "timekeepr: --confirm does not match example\n", del("--backup", file, "--confirm", "")...)
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatal("a backup was written before the flags were checked")
	}
	existing := filepath.Join(backups, "existing.sqlite")
	if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	expect(t, dir, "", 1, "", "timekeepr: "+existing+" already exists\n", del("--backup", existing, "--confirm", "example")...)
	if raw, err := os.ReadFile(existing); err != nil || string(raw) != "keep" {
		t.Error("existing file changed", err)
	}

	summary := func(events int, backup string) string {
		return fmt.Sprintf("Delete organization example (Example Company): 0 customers, 0 projects, 0 work types, 0 routes, "+
			"0 time entries, 0 mileage entries, 1 memberships, 0 API tokens, 0 annual hours targets, %d audit events. Backup: %s.\n", events, backup)
	}
	// created, member added, archived
	expect(t, dir, "example\n", 2, summary(3, file), "timekeepr: stdin is not a terminal; use --confirm example\n", del("--backup", file)...)
	if _, err := os.Stat(file); err != nil {
		t.Error("the backup is gone", err)
	}
	asTerminal(t)
	cancelled := filepath.Join(backups, "cancelled.sqlite")
	expect(t, dir, "sample\n", 1, summary(3, cancelled),
		"Type the organization slug to delete it: timekeepr: delete cancelled\n", del("--backup", cancelled)...)
	if _, err := os.Stat(cancelled); err != nil {
		t.Error("the backup is gone", err)
	}
	typed := filepath.Join(backups, "typed.sqlite")
	t.Chdir(backups)
	code, out, errs := cliRun(t, dir, "example\n", del("--backup", "typed.sqlite")...)
	want := summary(3, typed) + "deleted organization example; backup kept at " + typed + "\n"
	if code != 0 || out != want || errs != "Type the organization slug to delete it: " {
		t.Errorf("%d %q %q", code, out, errs)
	}
	ev := events(t, dir)
	if last := ev[len(ev)-1]; last.action != "organization.deleted" || last.org != "" {
		t.Errorf("%+v", last)
	}
	if prev := ev[len(ev)-2]; prev.action != "instance.backup_created" {
		t.Errorf("%+v", prev)
	}
	expect(t, dir, "", 0, "created organization example\n", "", "org", "create", "--name", "Again", "--slug", "example", "--timezone", "UTC")
}

// snapshot reads every table as sorted rows, without sessions.revoked_at.
func snapshot(t *testing.T, path string) map[string][]string {
	t.Helper()
	db, err := sql.Open("sqlite", database.DSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var tables []string
	rows, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	out := map[string][]string{}
	for _, table := range tables {
		rows, err := db.Query("SELECT * FROM " + table)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := rows.Scan(pointers...); err != nil {
				t.Fatal(err)
			}
			var line []string
			for i, column := range columns {
				if table != "sessions" || column != "revoked_at" {
					line = append(line, fmt.Sprintf("%s=%v", column, values[i]))
				}
			}
			out[table] = append(out[table], strings.Join(line, "|"))
		}
		rows.Close()
		slices.Sort(out[table])
	}
	return out
}

// TestBackupRestoreDemonstration is the SPEC §9 demonstration with synthetic
// data: back up an instance in use, change it, restore.
func TestBackupRestoreDemonstration(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	live := filepath.Join(dir, "timekeepr.db")
	for _, slug := range []string{"example", "sample"} {
		mustCLI(t, dir, "", "org", "create", "--name", "Organization "+slug, "--slug", slug, "--timezone", "Europe/Amsterdam")
	}
	mustCLI(t, dir, pw, "user", "create", "--username", "alice", "--display-name", "Alice Example", "--password-stdin")
	mustCLI(t, dir, "", "org", "add-user", "example", "alice")
	mustCLI(t, dir, "", "org", "add-user", "sample", "alice")

	db, err := database.OpenCLI(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	user, err := db.Queries().GetUserByUsername(ctx, "alice")
	check(err)
	cat, ent := &catalog.Service{DB: db}, &entries.Service{DB: db}
	actor := catalog.Actor{UserID: user.ID, Source: "ui"}
	text := func(v string) catalog.Opt[string] { return catalog.Opt[string]{Set: true, Value: v} }
	number := func(v int64) catalog.Opt[int64] { return catalog.Opt[int64]{Set: true, Value: v} }

	var org, customer, project, workType string
	var customerVersion int64
	var entry entries.TimeEntry
	timeEntry := func(description string) entries.TimeEntry {
		t.Helper()
		e, _, err := ent.CreateTime(ctx, entries.Org{ID: org, Timezone: "Europe/Amsterdam"}, actor, entries.TimeFields{
			UserID: text(user.ID), ProjectID: text(project), WorkTypeID: text(workType), WorkDate: text("2027-01-04"),
			DurationMinutes: number(90), Description: text(description)}, nil)
		check(err)
		return e
	}
	for _, slug := range []string{"sample", "example"} {
		o, err := db.Queries().GetOrganizationBySlug(ctx, slug)
		check(err)
		org = o.ID
		c, err := cat.CreateCustomer(ctx, org, actor, catalog.CustomerInput{Name: "Fictional Customer"})
		check(err)
		w, err := cat.CreateWorkType(ctx, org, actor, catalog.WorkTypeInput{Name: "Consulting"})
		check(err)
		billable := true
		p, err := cat.CreateProject(ctx, org, actor, catalog.ProjectInput{
			Name: "Website", CustomerID: &c.ID, TimeBillableDefault: &billable, MileageBillableDefault: &billable})
		check(err)
		customer, customerVersion, workType, project = c.ID, c.Version, w.ID, p.ID
		entry = timeEntry("Synthetic work")
		_, _, err = ent.CreateMileage(ctx, org, actor, entries.MileageCreate{MileageFields: entries.MileageFields{
			UserID: text(user.ID), ProjectID: text(project), WorkDate: text("2027-01-04"), DistanceMeters: number(12000),
			Origin: text("Office"), Destination: text("Customer"), Purpose: text("Synthetic visit")}}, nil)
		check(err)
	}
	_, _, _, err = auth.NewService(db, 24*time.Hour, time.Hour).Login(ctx, "alice", pw, "127.0.0.1", "")
	check(err)

	original := snapshot(t, live)
	file := filepath.Join(t.TempDir(), "demo.sqlite")
	mustCLI(t, dir, "", "backup", "create", "--output", file)

	// Change data after the backup.
	_, err = ent.DeleteTime(ctx, org, entry.ID, actor, entry.Version)
	check(err)
	renamed := "Renamed Customer"
	_, err = cat.UpdateCustomer(ctx, org, customer, actor, customerVersion, catalog.CustomerPatch{Name: &renamed})
	check(err)
	timeEntry("Added after the backup")
	changed := snapshot(t, live)
	check(db.Close())

	out := mustCLI(t, dir, "", "backup", "restore", "--input", file, "--yes")
	if !strings.HasSuffix(out, "; 1 sessions and 0 API tokens revoked\n") {
		t.Fatalf("%q", out)
	}

	restored := snapshot(t, live)
	if len(restored["audit_events"]) != len(original["audit_events"])+1 {
		t.Fatalf("%d audit events, had %d", len(restored["audit_events"]), len(original["audit_events"]))
	}
	for table, rows := range original {
		got := restored[table]
		if table == "audit_events" {
			got = slices.DeleteFunc(slices.Clone(got), func(r string) bool { return strings.Contains(r, "action=instance.restored|") })
		}
		if !slices.Equal(got, rows) {
			t.Errorf("%s differs:\n %v\n %v", table, got, rows)
		}
	}
	if len(restored) != len(original) {
		t.Errorf("%d tables, had %d", len(restored), len(original))
	}
	previous, err := filepath.Glob(live + ".before-restore-*")
	check(err)
	if len(previous) != 1 {
		t.Fatalf("previous %v", previous)
	}
	kept := snapshot(t, previous[0])
	for _, table := range []string{"customers", "time_entries"} {
		if !slices.Equal(kept[table], changed[table]) {
			t.Errorf("previous database lost the changes in %s", table)
		}
	}
	ev := events(t, dir)
	if last := ev[len(ev)-1]; last.action != "instance.restored" {
		t.Errorf("last event %+v", last)
	}
	var valid int
	check(openDB(t, dir).SQL().QueryRow("SELECT count(*) FROM sessions WHERE revoked_at IS NULL").Scan(&valid))
	if valid != 0 {
		t.Errorf("%d sessions still valid", valid)
	}
}
