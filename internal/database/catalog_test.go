package database

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

const (
	orgA = "0193c1d0-0000-7aaa-8bbb-00000000000a"
	orgB = "0193c1d0-0000-7aaa-8bbb-00000000000b"
)

// seedCatalog inserts two organizations, a user and one customer, project and
// work type in organization A with raw SQL.
func seedCatalog(t *testing.T, db *DB) {
	t.Helper()
	for _, stmt := range []string{
		"INSERT INTO users (id, username, display_name, created_at, updated_at) VALUES ('u1', 'alice', 'Alice', '" + stamp + "', '" + stamp + "')",
		"INSERT INTO organizations (id, name, slug, timezone, created_at, updated_at) VALUES ('" + orgA + "', 'A', 'a', 'UTC', '" + stamp + "', '" + stamp + "')",
		"INSERT INTO organizations (id, name, slug, timezone, created_at, updated_at) VALUES ('" + orgB + "', 'B', 'b', 'UTC', '" + stamp + "', '" + stamp + "')",
		catalogInsert("customers", "c1", orgA, "name, name_key", "'One', 'one'"),
		catalogInsert("projects", "p1", orgA, "name, name_key, time_billable_default, mileage_billable_default, customer_id", "'P', 'p', 1, 1, 'c1'"),
		catalogInsert("work_types", "w1", orgA, "name, name_key", "'Dev', 'dev'"),
	} {
		if _, err := db.SQL().Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

func catalogInsert(table, id, org, cols, vals string) string {
	return "INSERT INTO " + table + " (id, organization_id, " + cols + ", created_at, created_by, created_source, updated_at, updated_by, updated_source) " +
		"VALUES ('" + id + "', '" + org + "', " + vals + ", '" + stamp + "', 'u1', 'ui', '" + stamp + "', 'u1', 'ui')"
}

func TestMigrationUpgradesAnM1Database(t *testing.T) {
	dir := t.TempDir()
	db := open(t, dir)
	seedCatalog(t, db)
	// Roll the database back to M1: drop the later objects and the goose rows.
	// goose refuses a missing older version, so 00004 to 00006 go too.
	for _, stmt := range []string{
		"DROP TABLE annual_hours_targets", "DELETE FROM goose_db_version WHERE version_id = 6",
		"ALTER TABLE audit_events DROP COLUMN token_id", "DROP TABLE api_tokens",
		"DELETE FROM goose_db_version WHERE version_id = 5",
		"DROP TABLE idempotency_keys", "DROP TABLE mileage_entries", "DROP TABLE time_entries",
		"DELETE FROM goose_db_version WHERE version_id = 4",
		"DROP TABLE routes", "DROP TABLE project_work_type_rules", "DROP TABLE work_types", "DROP TABLE projects", "DROP TABLE customers",
		"ALTER TABLE organizations DROP COLUMN version",
		"DELETE FROM goose_db_version WHERE version_id = 3",
	} {
		if _, err := db.SQL().Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	must(t, db.Close())

	db = open(t, dir) // applies 00003 on top of the M1 data
	var version int
	must(t, db.SQL().QueryRow("SELECT version FROM organizations WHERE id = ?", orgA).Scan(&version))
	if version != 1 {
		t.Fatalf("existing organization version = %d, want 1", version)
	}
	var n int
	must(t, db.SQL().QueryRow("SELECT count(*) FROM users").Scan(&n))
	if n != 1 {
		t.Fatalf("users = %d", n)
	}
	for _, table := range []string{"customers", "projects", "work_types", "project_work_type_rules", "routes"} {
		must(t, db.SQL().QueryRow("SELECT count(*) FROM "+table).Scan(&n))
	}
}

func TestCompositeForeignKeysRejectCrossOrganizationRows(t *testing.T) {
	db := open(t, t.TempDir())
	seedCatalog(t, db)
	for name, stmt := range map[string]string{
		"project with a customer of another organization": catalogInsert("projects", "p2", orgB, "name, name_key, time_billable_default, mileage_billable_default, customer_id", "'P2', 'p2', 1, 1, 'c1'"),
		"route with a project of another organization":    catalogInsert("routes", "r2", orgB, "name, name_key, origin, destination, distance_meters, default_project_id", "'R', 'r', 'A', 'B', 10, 'p1'"),
		"rule linking another organization's records": "INSERT INTO project_work_type_rules (organization_id, project_id, work_type_id, time_billable, created_at, updated_at) " +
			"VALUES ('" + orgB + "', 'p1', 'w1', 0, '" + stamp + "', '" + stamp + "')",
	} {
		_, err := db.SQL().Exec(stmt)
		if err == nil || !strings.Contains(err.Error(), "FOREIGN KEY constraint failed") {
			t.Errorf("%s: got %v, want FOREIGN KEY constraint failed", name, err)
		}
	}
	// The same rows inside one organization are accepted, and NULL references are allowed.
	for _, stmt := range []string{
		catalogInsert("projects", "p3", orgA, "name, name_key, time_billable_default, mileage_billable_default, customer_id", "'P3', 'p3', 1, 1, 'c1'"),
		catalogInsert("projects", "p4", orgB, "name, name_key, time_billable_default, mileage_billable_default", "'P4', 'p4', 0, 0"),
		catalogInsert("routes", "r3", orgA, "name, name_key, origin, destination, distance_meters, default_project_id", "'R', 'r', 'A', 'B', 10, 'p1'"),
		"INSERT INTO project_work_type_rules (organization_id, project_id, work_type_id, time_billable, created_at, updated_at) " +
			"VALUES ('" + orgA + "', 'p1', 'w1', 0, '" + stamp + "', '" + stamp + "')",
	} {
		if _, err := db.SQL().Exec(stmt); err != nil {
			t.Errorf("%s: %v", stmt, err)
		}
	}
}

func TestPartialUniqueIndexesOnlyCoverActiveRows(t *testing.T) {
	db := open(t, t.TempDir())
	seedCatalog(t, db)
	exec := func(stmt string) error { _, err := db.SQL().Exec(stmt); return err }
	dup := catalogInsert("customers", "c2", orgA, "name, name_key", "'ONE', 'one'")
	if err := exec(dup); err == nil || !strings.Contains(err.Error(), "UNIQUE constraint failed") {
		t.Fatalf("active duplicate: %v", err)
	}
	// Archived rows don't block, in either direction, and other organizations are separate.
	must(t, exec("UPDATE customers SET archived_at = '"+stamp+"' WHERE id = 'c1'"))
	must(t, exec(dup))
	must(t, exec(catalogInsert("customers", "c3", orgB, "name, name_key", "'one', 'one'")))
	if err := exec("UPDATE customers SET archived_at = NULL WHERE id = 'c1'"); err == nil {
		t.Fatal("restoring over an active duplicate must fail")
	}
	// Project names: per customer, with internal projects as their own group.
	proj := func(id, cust string) string {
		if cust == "" {
			return catalogInsert("projects", id, orgA, "name, name_key, time_billable_default, mileage_billable_default", "'Admin', 'admin', 0, 0")
		}
		return catalogInsert("projects", id, orgA, "name, name_key, time_billable_default, mileage_billable_default, customer_id", "'Admin', 'admin', 0, 0, '"+cust+"'")
	}
	must(t, exec(proj("i1", "")))
	if err := exec(proj("i2", "")); err == nil {
		t.Fatal("two active internal projects with one name must fail")
	}
	must(t, exec(proj("i3", "c1")))
	if err := exec(proj("i4", "c1")); err == nil {
		t.Fatal("two active projects of one customer with one name must fail")
	}
}

func TestRollbackOfTheCatalogMigration(t *testing.T) {
	dir := t.TempDir()
	db := open(t, dir)
	provider, _, err := newProvider(db.SQL())
	must(t, err)
	if _, err := provider.DownTo(context.Background(), 2); err != nil {
		t.Fatal(err)
	}
	var n int
	err = db.SQL().QueryRow("SELECT count(*) FROM customers").Scan(&n)
	if err == nil || err == sql.ErrNoRows {
		t.Fatalf("customers must be gone: %v", err)
	}
}
