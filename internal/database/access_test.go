package database

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

const stamp = "2026-01-02T03:04:05.000Z"

func TestMigrationUpgradesAnM0Database(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "timekeepr.db")
	raw, err := sql.Open("sqlite", DSN(path))
	must(t, err)
	// An M0 database: goose version 1 applied, only the instance table.
	for _, stmt := range []string{
		"CREATE TABLE goose_db_version (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')))",
		"INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, 1), (1, 1)",
		"CREATE TABLE instance (id INTEGER PRIMARY KEY CHECK (id = 1), created_at TEXT NOT NULL)",
		"INSERT INTO instance (id, created_at) VALUES (1, '" + stamp + "')",
	} {
		_, err := raw.Exec(stmt)
		must(t, err)
	}
	must(t, raw.Close())

	db := open(t, dir)
	inst, err := db.Queries().GetInstance(context.Background())
	must(t, err)
	if inst.CreatedAt != stamp {
		t.Fatalf("instance changed: %+v", inst)
	}
	for _, table := range []string{"users", "organizations", "organization_memberships", "sessions", "audit_events"} {
		var n int
		must(t, db.SQL().QueryRow("SELECT count(*) FROM "+table).Scan(&n))
	}
}

func TestAuditEventsAreAppendOnly(t *testing.T) {
	db := open(t, t.TempDir())
	ctx := context.Background()
	must(t, db.Queries().InsertAuditEvent(ctx, dbq.InsertAuditEventParams{
		ID: "a", OccurredAt: stamp, ActorKind: "operator", Source: "cli", Action: "x", ResourceType: "user",
	}))
	for _, stmt := range []string{"UPDATE audit_events SET action = 'y'", "DELETE FROM audit_events"} {
		_, err := db.SQL().ExecContext(ctx, stmt)
		if err == nil || !strings.Contains(err.Error(), "append-only") {
			t.Errorf("%s: got %v, want an append-only error", stmt, err)
		}
	}
}

func TestAuditActorKindMustMatchActorUser(t *testing.T) {
	db := open(t, t.TempDir())
	err := db.Queries().InsertAuditEvent(context.Background(), dbq.InsertAuditEventParams{
		ID: "a", OccurredAt: stamp, ActorKind: "user", Source: "ui", Action: "x", ResourceType: "user",
	})
	if err == nil {
		t.Fatal("a user event without an actor_user_id was accepted")
	}
}

func TestSingleOwnerIndex(t *testing.T) {
	db := open(t, t.TempDir())
	q := db.Queries()
	ctx := context.Background()
	mk := func(id string, owner int64) error {
		return q.CreateUser(ctx, dbq.CreateUserParams{ID: id, Username: id, DisplayName: id, IsOwner: owner, CreatedAt: stamp, UpdatedAt: stamp})
	}
	must(t, mk("a", 1))
	must(t, mk("b", 0))
	if err := mk("c", 1); err == nil {
		t.Fatal("a second owner was accepted")
	}
}

func TestOpenCLIWithFreeLockMigratesAndHoldsTheLock(t *testing.T) {
	dir := t.TempDir()
	cli, err := OpenCLI(context.Background(), dir)
	must(t, err)
	if _, err := Open(context.Background(), dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("server open while the CLI runs: got %v, want ErrLocked", err)
	}
	must(t, cli.Close())
	open(t, dir)
}

func TestOpenCLIWhileServerRunsSharesTheDatabase(t *testing.T) {
	dir := t.TempDir()
	server := open(t, dir)
	cli, err := OpenCLI(context.Background(), dir)
	must(t, err)
	defer cli.Close()
	ctx := context.Background()
	must(t, cli.Tx(ctx, func(q *dbq.Queries) error {
		return q.CreateUser(ctx, dbq.CreateUserParams{ID: "u1", Username: "alice", DisplayName: "Alice", CreatedAt: stamp, UpdatedAt: stamp})
	}))
	got, err := server.Queries().GetUserByUsername(ctx, "alice")
	must(t, err)
	if got.ID != "u1" {
		t.Fatalf("server did not see the CLI write: %+v", got)
	}
	must(t, cli.Close())
	if err := server.Ping(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestOpenCLIWithoutDatabaseWhileLocked(t *testing.T) {
	dir := t.TempDir()
	open(t, dir)
	// Remove the database file out from under the lock holder.
	must(t, os.Remove(filepath.Join(dir, "timekeepr.db")))
	_, err := OpenCLI(context.Background(), dir)
	if err == nil || !strings.HasPrefix(err.Error(), "no database in ") {
		t.Fatalf("got %v, want a no database error", err)
	}
}

func TestOpenCLISchemaMismatchWhileLocked(t *testing.T) {
	dir := t.TempDir()
	server := open(t, dir)
	_, err := server.SQL().Exec("INSERT INTO goose_db_version (version_id, is_applied) VALUES (9, 1)")
	must(t, err)
	_, err = OpenCLI(context.Background(), dir)
	var mismatch *SchemaMismatchError
	if !errors.As(err, &mismatch) || mismatch.Database != 9 || mismatch.Binary != 6 {
		t.Fatalf("got %v, want SchemaMismatchError{9, 6}", err)
	}
	want := "database schema version 9 does not match this binary (6); run the same TimeKeepr version as the server"
	if err.Error() != want {
		t.Fatalf("got %q, want %q", err, want)
	}
}

func TestTxRollsBackOnError(t *testing.T) {
	db := open(t, t.TempDir())
	ctx := context.Background()
	boom := errors.New("boom")
	err := db.Tx(ctx, func(q *dbq.Queries) error {
		must(t, q.CreateUser(ctx, dbq.CreateUserParams{ID: "u", Username: "u", DisplayName: "u", CreatedAt: stamp, UpdatedAt: stamp}))
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v", err)
	}
	if _, err := db.Queries().GetUserByID(ctx, "u"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("row survived a rollback: %v", err)
	}
}

func TestConcurrentWritesFromTwoHandles(t *testing.T) {
	dir := t.TempDir()
	server := open(t, dir)
	cli, err := OpenCLI(context.Background(), dir)
	must(t, err)
	defer cli.Close()
	ctx := context.Background()
	var wg sync.WaitGroup
	errs := make(chan error, 40)
	for i, db := range []*DB{server, cli} {
		for j := range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				id := string(rune('a'+i)) + string(rune('a'+j))
				errs <- db.Tx(ctx, func(q *dbq.Queries) error {
					return q.CreateUser(ctx, dbq.CreateUserParams{ID: id, Username: id, DisplayName: id, CreatedAt: stamp, UpdatedAt: stamp})
				})
			}()
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		must(t, err)
	}
	users, err := server.Queries().ListUsers(ctx)
	must(t, err)
	if len(users) != 40 {
		t.Fatalf("got %d users, want 40", len(users))
	}
}
