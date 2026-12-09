package database

import (
	"context"
	"strings"
	"testing"
)

func exec(t *testing.T, db *DB, stmts ...string) {
	t.Helper()
	for _, stmt := range stmts {
		if _, err := db.SQL().Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

// seedEntries adds a member to organization A, and a project, work type and
// member that belong only to organization B.
func seedEntries(t *testing.T, db *DB) {
	t.Helper()
	seedCatalog(t, db)
	exec(t, db,
		"INSERT INTO users (id, username, display_name, created_at, updated_at) VALUES ('u2', 'bob', 'Bob', '"+stamp+"', '"+stamp+"')",
		"INSERT INTO organization_memberships (organization_id, user_id, created_at) VALUES ('"+orgA+"', 'u1', '"+stamp+"')",
		"INSERT INTO organization_memberships (organization_id, user_id, created_at) VALUES ('"+orgB+"', 'u2', '"+stamp+"')",
		catalogInsert("projects", "pb", orgB, "name, name_key, time_billable_default, mileage_billable_default", "'PB', 'pb', 1, 1"),
		catalogInsert("work_types", "wb", orgB, "name, name_key", "'Dev', 'dev'"),
	)
}

type entryRow struct{ id, user, project, workType, extraCols, extraVals string }

func timeInsert(r entryRow) string {
	return catalogInsert("time_entries", r.id, orgA,
		"user_id, project_id, work_type_id, work_date, duration_minutes, description, search_key, is_billable"+r.extraCols,
		"'"+r.user+"', '"+r.project+"', '"+r.workType+"', '2027-01-15', 60, 'd', 'd', 1"+r.extraVals)
}

func mileageInsert(r entryRow) string {
	return catalogInsert("mileage_entries", r.id, orgA,
		"user_id, project_id, work_date, distance_meters, origin, destination, return_trip, purpose, search_key, is_billable"+r.extraCols,
		"'"+r.user+"', '"+r.project+"', '2027-01-15', 10, 'A', 'B', 0, 'p', 'p', 1"+r.extraVals)
}

func TestEntryConstraints(t *testing.T) {
	db := open(t, t.TempDir())
	seedEntries(t, db)
	exec(t, db, timeInsert(entryRow{id: "t1", user: "u1", project: "p1", workType: "w1"}), mileageInsert(entryRow{id: "m1", user: "u1", project: "p1"}))
	for name, tc := range map[string]struct{ stmt, want string }{
		"time with another organization's project":     {timeInsert(entryRow{id: "t2", user: "u1", project: "pb", workType: "w1"}), "FOREIGN KEY"},
		"time with another organization's work type":   {timeInsert(entryRow{id: "t3", user: "u1", project: "p1", workType: "wb"}), "FOREIGN KEY"},
		"time for a member of another organization":    {timeInsert(entryRow{id: "t4", user: "u2", project: "p1", workType: "w1"}), "FOREIGN KEY"},
		"mileage with another organization's project":  {mileageInsert(entryRow{id: "m2", user: "u1", project: "pb"}), "FOREIGN KEY"},
		"mileage for a member of another organization": {mileageInsert(entryRow{id: "m3", user: "u2", project: "p1"}), "FOREIGN KEY"},
		"processed non-billable time":                  {"UPDATE time_entries SET is_billable = 0, processed_at = '" + stamp + "', processed_by = 'u1' WHERE id = 't1'", "CHECK"},
		"processed non-billable mileage":               {"UPDATE mileage_entries SET is_billable = 0, processed_at = '" + stamp + "', processed_by = 'u1' WHERE id = 'm1'", "CHECK"},
		"half-set timing":                              {timeInsert(entryRow{id: "t5", user: "u1", project: "p1", workType: "w1", extraCols: ", start_time", extraVals: ", '09:00'"}), "CHECK"},
	} {
		_, err := db.SQL().Exec(tc.stmt)
		if err == nil || !strings.Contains(err.Error(), tc.want+" constraint failed") {
			t.Errorf("%s: got %v, want %s constraint failed", name, err, tc.want)
		}
	}
}

func TestMigrationUpgradesAnM2Database(t *testing.T) {
	dir := t.TempDir()
	db := open(t, dir)
	seedCatalog(t, db)
	provider, _, err := newProvider(db.SQL())
	must(t, err)
	if _, err := provider.DownTo(context.Background(), 3); err != nil {
		t.Fatal(err)
	}
	must(t, db.Close())

	db = open(t, dir) // applies 00004 on top of the M2 data
	var n int
	must(t, db.SQL().QueryRow("SELECT count(*) FROM projects").Scan(&n))
	if n != 1 {
		t.Fatalf("projects = %d", n)
	}
	for _, table := range []string{"time_entries", "mileage_entries", "idempotency_keys"} {
		must(t, db.SQL().QueryRow("SELECT count(*) FROM "+table).Scan(&n))
	}
}
