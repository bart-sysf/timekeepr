package database

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

func open(t *testing.T, dir string) *DB {
	t.Helper()
	db, err := Open(context.Background(), dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestOpenCreatesDirectoryAndFilesWithModes(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	db := open(t, dir)
	for path, want := range map[string]os.FileMode{
		dir:                                  0o700,
		filepath.Join(dir, "timekeepr.db"):   0o600,
		filepath.Join(dir, "timekeepr.lock"): 0o600,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode %o, want %o", path, got, want)
		}
	}
	_ = db
}

func TestEveryConnectionHasPragmas(t *testing.T) {
	db := open(t, t.TempDir())
	ctx := context.Background()
	// Hold several connections at once so the pool opens more than one.
	var conns []interface{ Close() error }
	for range 3 {
		c, err := db.SQL().Conn(ctx)
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
		var fk, timeout, sync int
		var mode string
		must(t, c.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk))
		must(t, c.QueryRowContext(ctx, "PRAGMA busy_timeout").Scan(&timeout))
		must(t, c.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode))
		must(t, c.QueryRowContext(ctx, "PRAGMA synchronous").Scan(&sync))
		if fk != 1 || timeout != 5000 || mode != "wal" || sync != 1 {
			t.Errorf("pragmas fk=%d busy=%d journal=%s sync=%d", fk, timeout, mode, sync)
		}
	}
	for _, c := range conns {
		_ = c.Close()
	}
}

func TestTransactionsBeginImmediate(t *testing.T) {
	db := open(t, t.TempDir())
	ctx := context.Background()
	tx, err := db.SQL().BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	// With BEGIN IMMEDIATE the write lock is held at once, so a second
	// transaction on another connection cannot begin until busy_timeout.
	other, err := db.SQL().Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := other.ExecContext(ctx, "PRAGMA busy_timeout = 50"); err != nil {
		t.Fatal(err)
	}
	if _, err := other.ExecContext(ctx, "BEGIN IMMEDIATE"); err == nil {
		t.Fatal("second BEGIN IMMEDIATE succeeded while the first transaction holds the write lock")
	}
}

func TestSecondOpenOnSameDirectoryFails(t *testing.T) {
	dir := t.TempDir()
	open(t, dir)
	_, err := Open(context.Background(), dir)
	if !errors.Is(err, ErrLocked) {
		t.Fatalf("got %v, want ErrLocked", err)
	}
	want := "database: another TimeKeepr server is using " + dir
	if err.Error() != want {
		t.Fatalf("got %q, want %q", err, want)
	}
}

func TestRestartKeepsCreatedAt(t *testing.T) {
	dir := t.TempDir()
	first := open(t, dir)
	a, err := dbq.New(first.SQL()).GetInstance(context.Background())
	must(t, err)
	if !strings.HasSuffix(a.CreatedAt, "Z") {
		t.Errorf("created_at %q should be UTC", a.CreatedAt)
	}
	if _, err := time.Parse(TimeLayout, a.CreatedAt); err != nil {
		t.Errorf("created_at %q does not match TimeLayout: %v", a.CreatedAt, err)
	}
	must(t, first.Close())
	time.Sleep(5 * time.Millisecond)
	second := open(t, dir)
	b, err := dbq.New(second.SQL()).GetInstance(context.Background())
	must(t, err)
	if a != b {
		t.Fatalf("instance changed across restart: %+v vs %+v", a, b)
	}
	var versions int
	must(t, second.SQL().QueryRow("SELECT count(*) FROM goose_db_version WHERE version_id > 0").Scan(&versions))
	if versions != 2 {
		t.Fatalf("applied %d migrations, want 2", versions)
	}
}

func TestSchemaNewerThanBinaryIsRefusedAndUntouched(t *testing.T) {
	dir := t.TempDir()
	db := open(t, dir)
	_, err := db.SQL().Exec("INSERT INTO goose_db_version (version_id, is_applied) VALUES (7, 1)")
	must(t, err)
	before := snapshot(t, db.SQL())
	must(t, db.Close())

	_, err = Open(context.Background(), dir)
	raw, rerr := sql.Open("sqlite", DSN(filepath.Join(dir, "timekeepr.db")))
	must(t, rerr)
	defer raw.Close()
	if after := snapshot(t, raw); after != before {
		t.Errorf("a refused open changed the database:\nbefore %s\nafter  %s", before, after)
	}
	var tooNew *SchemaTooNewError
	if !errors.As(err, &tooNew) || tooNew.Database != 7 || tooNew.Supported != 2 {
		t.Fatalf("got %v, want SchemaTooNewError{7, 2}", err)
	}
	want := "database: schema version 7 is newer than this TimeKeepr supports (2); upgrade TimeKeepr"
	if err.Error() != want {
		t.Fatalf("got %q, want %q", err, want)
	}
	if !errors.Is(err, ErrSchemaTooNew) {
		t.Fatal("error should match ErrSchemaTooNew")
	}
}

// snapshot summarizes the migration rows and the instance row.
func snapshot(t *testing.T, db *sql.DB) string {
	t.Helper()
	var versions, created string
	must(t, db.QueryRow("SELECT group_concat(version_id || ':' || is_applied) FROM (SELECT * FROM goose_db_version ORDER BY version_id)").Scan(&versions))
	must(t, db.QueryRow("SELECT created_at FROM instance WHERE id = 1").Scan(&created))
	return versions + " | " + created
}

func TestPing(t *testing.T) {
	db := open(t, t.TempDir())
	must(t, db.Ping(context.Background()))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
