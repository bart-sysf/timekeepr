package database

import (
	"context"
	"database/sql"
	"strings"
	"testing"
)

// triggers returns the stored SQL of the audit triggers.
func triggers(t *testing.T, db *DB) string {
	t.Helper()
	var got string
	must(t, db.SQL().QueryRow("SELECT group_concat(sql) FROM (SELECT sql FROM sqlite_master WHERE type = 'trigger' ORDER BY name)").Scan(&got))
	return got
}

func TestMigration00005(t *testing.T) {
	dir := t.TempDir()
	db := open(t, dir)
	seedEntries(t, db)
	provider, _, err := newProvider(db.SQL())
	must(t, err)
	// An M4 database: everything up to 00004, with an audit event.
	_, err = provider.DownTo(context.Background(), 4)
	must(t, err)
	exec(t, db, "INSERT INTO audit_events (id, occurred_at, organization_id, actor_kind, source, action, resource_type) "+
		"VALUES ('a1', '"+stamp+"', '"+orgA+"', 'operator', 'cli', 'x', 'user')")
	before := triggers(t, db)
	must(t, db.Close())

	db = open(t, dir) // applies 00005
	var token sql.NullString
	must(t, db.SQL().QueryRow("SELECT token_id FROM audit_events WHERE id = 'a1'").Scan(&token))
	if token.Valid {
		t.Fatalf("existing event token_id = %q, want NULL", token.String)
	}
	if got := triggers(t, db); got != before {
		t.Fatalf("triggers changed:\n%s\nwant:\n%s", got, before)
	}
	insert := func(id, org, user, preset string) error {
		_, err := db.SQL().Exec("INSERT INTO api_tokens (id, organization_id, user_id, label, preset, token_digest, token_hint, created_at, expires_at) " +
			"VALUES ('" + id + "', '" + org + "', '" + user + "', 'l', '" + preset + "', '" + id + "', 'tkr_abcd', '" + stamp + "', '" + stamp + "')")
		return err
	}
	must(t, insert("k1", orgA, "u1", "agent"))
	must(t, insert("k2", orgA, "u1", "agent-reports"))
	for name, err := range map[string]error{
		"unknown preset":        insert("k3", orgA, "u1", "admin"),
		"member of another org": insert("k4", orgA, "u2", "agent"),
	} {
		if err == nil || !strings.Contains(err.Error(), "constraint failed") {
			t.Errorf("%s: %v", name, err)
		}
	}
	exec(t, db, "INSERT INTO audit_events (id, occurred_at, organization_id, actor_kind, source, action, resource_type, token_id) "+
		"VALUES ('a2', '"+stamp+"', '"+orgA+"', 'operator', 'cli', 'x', 'user', 'k1')")
	if _, err := db.SQL().Exec("INSERT INTO audit_events (id, occurred_at, actor_kind, source, action, resource_type, token_id) " +
		"VALUES ('a3', '" + stamp + "', 'operator', 'cli', 'x', 'user', 'missing')"); err == nil {
		t.Error("an event for a missing token was accepted")
	}

	// The down migration drops the column and the table, with data present.
	provider, _, err = newProvider(db.SQL())
	must(t, err)
	_, err = provider.DownTo(context.Background(), 4)
	must(t, err)
	for _, query := range []string{"SELECT count(*) FROM api_tokens", "SELECT token_id FROM audit_events"} {
		var v any
		if err := db.SQL().QueryRow(query).Scan(&v); err == nil || err == sql.ErrNoRows {
			t.Errorf("%s: still works after the down migration (%v)", query, err)
		}
	}
	if got := triggers(t, db); got != before {
		t.Fatalf("triggers changed by the down migration:\n%s", got)
	}
}
