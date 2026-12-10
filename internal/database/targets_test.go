package database

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"testing"
)

func TestMigration00006(t *testing.T) {
	dir := t.TempDir()
	db := open(t, dir)
	seedEntries(t, db)
	provider, _, err := newProvider(db.SQL())
	must(t, err)
	// An M6 database: everything up to 00005, with an entry.
	_, err = provider.DownTo(context.Background(), 5)
	must(t, err)
	exec(t, db, timeInsert(entryRow{id: "t1", user: "u1", project: "p1", workType: "w1"}))
	must(t, db.Close())

	db = open(t, dir) // applies 00006
	var minutes, targets int
	must(t, db.SQL().QueryRow("SELECT duration_minutes FROM time_entries WHERE id = 't1'").Scan(&minutes))
	must(t, db.SQL().QueryRow("SELECT count(*) FROM annual_hours_targets").Scan(&targets))
	if minutes != 60 || targets != 0 {
		t.Fatalf("existing minutes %d, targets %d", minutes, targets)
	}
	insert := func(org, user string, year, target int) error {
		_, err := db.SQL().Exec("INSERT INTO annual_hours_targets (organization_id, user_id, year, target_minutes, created_at, created_by, updated_at, updated_by) "+
			"VALUES (?, ?, ?, ?, ?, 'u1', ?, 'u1')", org, user, year, target, stamp, stamp)
		return err
	}
	must(t, insert(orgA, "u1", 1900, 1))
	must(t, insert(orgA, "u1", 9999, 527040))
	for name, err := range map[string]error{
		"same member and year":  insert(orgA, "u1", 1900, 2),
		"member of another org": insert(orgA, "u2", 2026, 60),
		"year too small":        insert(orgA, "u1", 1899, 60),
		"year too large":        insert(orgA, "u1", 10000, 60),
		"no minutes":            insert(orgA, "u1", 2026, 0),
		"too many minutes":      insert(orgA, "u1", 2027, 527041),
	} {
		if err == nil || !strings.Contains(err.Error(), "constraint failed") {
			t.Errorf("%s: %v", name, err)
		}
	}

	// The down migration drops the index and the table, with data present.
	provider, _, err = newProvider(db.SQL())
	must(t, err)
	_, err = provider.DownTo(context.Background(), 5)
	must(t, err)
	var n int
	must(t, db.SQL().QueryRow("SELECT count(*) FROM sqlite_master WHERE name LIKE 'annual_hours_targets%'").Scan(&n))
	if n != 0 {
		t.Error(strconv.Itoa(n) + " objects left after the down migration")
	}
	var left sql.NullInt64
	must(t, db.SQL().QueryRow("SELECT count(*) FROM time_entries").Scan(&left))
	if left.Int64 != 1 {
		t.Error("entries changed", left.Int64)
	}
}
