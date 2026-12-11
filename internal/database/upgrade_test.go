package database

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
)

// schema5 returns a data directory holding a seeded database that is one
// migration behind this binary.
func schema5(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	db := open(t, dir)
	seedCatalog(t, db)
	for _, stmt := range []string{"DROP TABLE annual_hours_targets", "DELETE FROM goose_db_version WHERE version_id = 6"} {
		_, err := db.SQL().Exec(stmt)
		must(t, err)
	}
	must(t, db.Close())
	return dir
}

// A first start that stopped after the migrations, before the instance row,
// left no data behind.
func TestNeverStartedDatabaseSkipsPreUpgradeBackup(t *testing.T) {
	dir := t.TempDir()
	db := open(t, dir)
	for _, stmt := range []string{"DROP TABLE annual_hours_targets", "DELETE FROM goose_db_version WHERE version_id = 6", "DELETE FROM instance"} {
		_, err := db.SQL().Exec(stmt)
		must(t, err)
	}
	must(t, db.Close())

	upgraded, err := Open(context.Background(), dir, BeforeUpgrade(func(context.Context, *sql.DB, int64, int64) error {
		t.Error("the pre-upgrade hook ran for a database that never started")
		return nil
	}))
	must(t, err)
	defer upgraded.Close()
	var version, instances int64
	must(t, upgraded.SQL().QueryRow("SELECT max(version_id) FROM goose_db_version").Scan(&version))
	must(t, upgraded.SQL().QueryRow("SELECT count(*) FROM instance").Scan(&instances))
	if version != 6 || instances != 1 {
		t.Fatalf("version %d with %d instance rows, want 6 with 1", version, instances)
	}
}

func rawSnapshot(t *testing.T, dir string) string {
	t.Helper()
	raw, err := sql.Open("sqlite", DSN(filepath.Join(dir, "timekeepr.db")))
	must(t, err)
	defer raw.Close()
	return snapshot(t, raw)
}

type hookCall struct{ from, to, tables int64 }

// recording returns a hook that notes each call, whether the newest table
// existed at that moment, and returns err.
func recording(t *testing.T, calls *[]hookCall, err error) Option {
	return BeforeUpgrade(func(ctx context.Context, db *sql.DB, from, to int64) error {
		c := hookCall{from: from, to: to}
		must(t, db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name = 'annual_hours_targets'").Scan(&c.tables))
		*calls = append(*calls, c)
		return err
	})
}

var openers = map[string]func(context.Context, string, ...Option) (*DB, error){"Open": Open, "OpenCLI": OpenCLI}

func TestUpgradeHookRunsBeforeTheMigration(t *testing.T) {
	for name, opener := range openers {
		t.Run(name, func(t *testing.T) {
			dir := schema5(t)
			var calls []hookCall
			db, err := opener(context.Background(), dir, recording(t, &calls, nil))
			must(t, err)
			defer db.Close()
			if len(calls) != 1 || calls[0] != (hookCall{from: 5, to: 6}) {
				t.Fatalf("hook calls %+v, want one from 5 to 6 before the migration", calls)
			}
			var version int64
			must(t, db.SQL().QueryRow("SELECT max(version_id) FROM goose_db_version").Scan(&version))
			if version != 6 {
				t.Fatalf("version %d, want 6", version)
			}
		})
	}
}

func TestFailedUpgradeHookLeavesTheDatabaseAndTheLock(t *testing.T) {
	for name, opener := range openers {
		t.Run(name, func(t *testing.T) {
			dir := schema5(t)
			before := rawSnapshot(t, dir)
			cause := errors.New("disk full")
			var calls []hookCall
			_, err := opener(context.Background(), dir, recording(t, &calls, cause))
			if !errors.Is(err, ErrPreUpgradeBackup) || !errors.Is(err, cause) {
				t.Fatalf("got %v, want ErrPreUpgradeBackup wrapping the cause", err)
			}
			if want := "database: pre-upgrade backup failed, schema 5 not upgraded to 6: disk full"; err.Error() != want {
				t.Fatalf("got %q, want %q", err, want)
			}
			if after := rawSnapshot(t, dir); after != before {
				t.Errorf("a refused upgrade changed the database:\nbefore %s\nafter  %s", before, after)
			}
			open(t, dir) // the lock was released
		})
	}
}

func TestUpgradeHookIsSkipped(t *testing.T) {
	hook := BeforeUpgrade(func(context.Context, *sql.DB, int64, int64) error {
		return errors.New("must not be called")
	})
	t.Run("new and current database", func(t *testing.T) {
		dir := t.TempDir()
		for range 2 {
			db, err := Open(context.Background(), dir, hook)
			must(t, err)
			must(t, db.Close())
		}
	})
	t.Run("newer database", func(t *testing.T) {
		dir := t.TempDir()
		db := open(t, dir)
		_, err := db.SQL().Exec("INSERT INTO goose_db_version (version_id, is_applied) VALUES (7, 1)")
		must(t, err)
		must(t, db.Close())
		if _, err := Open(context.Background(), dir, hook); !errors.Is(err, ErrSchemaTooNew) {
			t.Fatalf("got %v, want ErrSchemaTooNew", err)
		}
	})
}
