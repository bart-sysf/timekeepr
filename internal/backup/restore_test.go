package backup

import (
	"bytes"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/lock"
)

var now = time.Date(2027, 1, 15, 10, 15, 0, 0, time.UTC)

const previousName = "timekeepr.db.before-restore-20270115T101500Z"

func yes(string) bool { return true }

// seeded returns a stopped instance's directory and a backup of it, taken
// before a third organization was added.
func seeded(t *testing.T) (dir, backupFile string) {
	t.Helper()
	dir = t.TempDir()
	db := instance(t, dir)
	run(t, db.SQL(), `INSERT INTO users (id, username, display_name, created_at, updated_at)
		VALUES ('u1', 'alice', 'Alice Example', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z')`)
	run(t, db.SQL(), `INSERT INTO sessions (id, token_digest, user_id, created_at, last_seen_at, expires_at)
		VALUES ('s1', 'd1', 'u1', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z', '2030-01-01T00:00:00.000Z')`)
	backupFile = filepath.Join(t.TempDir(), "b.sqlite")
	if _, err := Create(ctx, db.SQL(), backupFile); err != nil {
		t.Fatal(err)
	}
	run(t, db.SQL(), `INSERT INTO organizations (id, name, slug, timezone, created_at, updated_at)
		VALUES ('org-later', 'Later', 'later', 'UTC', '2026-01-02T00:00:00.000Z', '2026-01-02T00:00:00.000Z')`)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return dir, backupFile
}

func count(t *testing.T, path, query string) int {
	t.Helper()
	db, err := sql.Open("sqlite", database.DSN(path))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRestore(t *testing.T) {
	dir, file := seeded(t)
	live := filepath.Join(dir, "timekeepr.db")
	// A crashed restore left a copy and a WAL behind.
	for _, name := range []string{"timekeepr.db.restoring", "timekeepr.db.restoring-wal"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("stale"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var summary string
	res, err := Restore(ctx, dir, file, nil, now, func(s string) bool { summary = s; return true })
	if err != nil {
		t.Fatal(err)
	}
	if want := "Restore " + file + " (schema version 6, organizations: example, sample) over " + live + "?"; summary != want {
		t.Errorf("summary %q, want %q", summary, want)
	}
	previous := filepath.Join(dir, previousName)
	newest := database.NewestVersion()
	if res != (RestoreResult{Input: file, Previous: previous, SessionsRevoked: 1, BackupSchema: newest, Schema: newest}) {
		t.Errorf("%+v", res)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"timekeepr.db", previousName, "timekeepr.lock"}) {
		t.Errorf("files %v", got)
	}
	if st, err := os.Stat(live); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v %v", st.Mode(), err)
	}
	if n := count(t, live, "SELECT count(*) FROM organizations"); n != 2 {
		t.Errorf("restored organizations %d", n)
	}
	if n := count(t, previous, "SELECT count(*) FROM organizations"); n != 3 {
		t.Errorf("previous organizations %d", n)
	}
	if n := count(t, live, "SELECT count(*) FROM sessions WHERE revoked_at IS NULL"); n != 0 {
		t.Errorf("%d sessions still valid", n)
	}
	if n := count(t, live, `SELECT count(*) FROM audit_events WHERE action = 'instance.restored' AND actor_kind = 'operator'
		AND source = 'cli' AND resource_type = 'instance' AND organization_id IS NULL
		AND changes = '{"backup_schema_version":6,"file":"b.sqlite","schema_version":6,"sessions_revoked":1,"tokens_revoked":0}'`); n != 1 {
		t.Errorf("restore event %d", n)
	}

	// The lock is released, and a second restore in the same second never
	// overwrites the previous database.
	before := read(t, previous)
	_, err = Restore(ctx, dir, file, nil, now, yes)
	wantError(t, err, "restore stopped: "+previous+" already exists")
	for _, name := range []string{"timekeepr.db", previousName, "timekeepr.db.restoring"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("state report misses %s: %v", name, err)
		}
	}
	if !bytes.Equal(before, read(t, previous)) {
		t.Error("previous database changed")
	}
}

func TestRestoreNewHostAndStdin(t *testing.T) {
	_, file := seeded(t)
	dir := filepath.Join(t.TempDir(), "data")
	incoming := filepath.Join(dir, "timekeepr.db.incoming")
	res, err := Restore(ctx, dir, "-", bytes.NewReader(read(t, file)), now, yes)
	if err != nil {
		t.Fatal(err)
	}
	if res.Previous != "" || res.Input != incoming || res.SessionsRevoked != 1 {
		t.Errorf("%+v", res)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"timekeepr.db", "timekeepr.lock"}) {
		t.Errorf("files %v", got)
	}
	// A WAL-mode upload leaves no sidecars behind.
	wal := filepath.Join(t.TempDir(), "wal.sqlite")
	if err := os.WriteFile(wal, read(t, file), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", database.DSN(wal))
	if err != nil {
		t.Fatal(err)
	}
	run(t, db, "UPDATE organizations SET name = name")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if _, err := Restore(ctx, other, "-", bytes.NewReader(read(t, wal)), now, yes); err != nil {
		t.Fatal(err)
	}
	if got := names(t, other); !slices.Equal(got, []string{"timekeepr.db", "timekeepr.lock"}) {
		t.Errorf("files %v", got)
	}
	// A stale upload is replaced, and removed after a failure too.
	if err := os.WriteFile(incoming, []byte("stale"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = Restore(ctx, dir, "-", strings.NewReader("junk, not a database at all"), now, yes)
	wantError(t, err, "not a TimeKeepr backup: not a SQLite database")
	if _, err := os.Stat(incoming); !os.IsNotExist(err) {
		t.Errorf("incoming kept: %v", err)
	}
}

func TestRestoreRefuses(t *testing.T) {
	dir, file := seeded(t)
	live := filepath.Join(dir, "timekeepr.db")
	before := read(t, live)
	refused := func(input, prefix string) {
		t.Helper()
		_, err := Restore(ctx, dir, input, nil, now, func(string) bool { t.Error("asked to confirm"); return true })
		wantError(t, err, prefix)
		if !bytes.Equal(before, read(t, live)) {
			t.Fatal("the current database changed")
		}
	}

	held, err := lock.Acquire(filepath.Join(dir, "timekeepr.lock"))
	if err != nil {
		t.Fatal(err)
	}
	refused(file, "stop the server before restoring; another TimeKeepr server is using "+dir)
	if err := held.Release(); err != nil {
		t.Fatal(err)
	}

	missing := filepath.Join(dir, "missing.sqlite")
	refused(missing, missing+" does not exist")
	refused(live, "the input is the current database")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(live, link); err != nil {
		t.Fatal(err)
	}
	refused(link, "the input is the current database")
	for _, name := range []string{"timekeepr.db.restoring", "timekeepr.db.incoming"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, read(t, file), 0o600); err != nil {
			t.Fatal(err)
		}
		refused(path, "the input is the current database")
		if !bytes.Equal(read(t, path), read(t, file)) {
			t.Errorf("%s was touched", name)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}

	refused(rawDB(t, "CREATE TABLE other (id INTEGER)"), "not a TimeKeepr backup: missing table instance")
	damaged := filepath.Join(t.TempDir(), "damaged.sqlite")
	if err := os.WriteFile(damaged, read(t, file), 0o600); err != nil {
		t.Fatal(err)
	}
	corrupt(t, damaged)
	refused(damaged, "backup failed the integrity check")

	newer := filepath.Join(t.TempDir(), "newer.sqlite")
	if err := os.WriteFile(newer, read(t, file), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", newer)
	if err != nil {
		t.Fatal(err)
	}
	run(t, db, "INSERT INTO goose_db_version (version_id, is_applied) VALUES (99, 1)")
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	refused(newer, "the backup has schema version 99, newer than this TimeKeepr supports (6); upgrade TimeKeepr first")

	_, err = Restore(ctx, dir, file, nil, now, func(string) bool { return false })
	if !errors.Is(err, ErrCancelled) || err.Error() != "restore cancelled" {
		t.Errorf("cancel: %v", err)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"timekeepr.db", "timekeepr.lock"}) {
		t.Errorf("files %v", got)
	}
}

// olderSchema is a minimal backup from before the first access migration.
func olderSchema(t *testing.T, extra ...string) string {
	t.Helper()
	return rawDB(t, append([]string{
		"CREATE TABLE goose_db_version (id INTEGER PRIMARY KEY AUTOINCREMENT, version_id INTEGER NOT NULL, is_applied INTEGER NOT NULL, tstamp TIMESTAMP DEFAULT (datetime('now')))",
		"INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, 1), (1, 1)",
		"CREATE TABLE instance (id INTEGER PRIMARY KEY CHECK (id = 1), created_at TEXT NOT NULL)",
		"INSERT INTO instance VALUES (1, '2026-01-01T00:00:00.000Z')",
	}, extra...)...)
}

func TestRestoreMigratesAnOlderBackup(t *testing.T) {
	dir := t.TempDir()
	res, err := Restore(ctx, dir, olderSchema(t), nil, now, yes)
	if err != nil {
		t.Fatal(err)
	}
	if res.BackupSchema != 1 || res.Schema != database.NewestVersion() {
		t.Errorf("%+v", res)
	}
	if n := count(t, filepath.Join(dir, "timekeepr.db"), "SELECT count(*) FROM time_entries"); n != 0 {
		t.Error(n)
	}
}

func TestRestoreFailingMigrationKeepsTheCurrentDatabase(t *testing.T) {
	dir, _ := seeded(t)
	live := filepath.Join(dir, "timekeepr.db")
	before := read(t, live)
	// Migration 2 creates users, so it fails on this one.
	_, err := Restore(ctx, dir, olderSchema(t, "CREATE TABLE users (x)"), nil, now, yes)
	if err == nil {
		t.Fatal("no error")
	}
	if !bytes.Equal(before, read(t, live)) {
		t.Error("the current database changed")
	}
	if got := names(t, dir); !slices.Equal(got, []string{"timekeepr.db", "timekeepr.lock"}) {
		t.Errorf("files %v", got)
	}
}

func TestRestoreOverADamagedDatabase(t *testing.T) {
	_, file := seeded(t)
	dir := t.TempDir()
	damaged := map[string]string{"timekeepr.db": "garbage", "timekeepr.db-wal": "wal garbage", "timekeepr.db-shm": "shm garbage"}
	for name, content := range damaged {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	res, err := Restore(ctx, dir, file, nil, now, yes)
	if err != nil {
		t.Fatal(err)
	}
	if res.Previous != filepath.Join(dir, previousName) {
		t.Errorf("%+v", res)
	}
	for name, content := range damaged {
		kept := strings.Replace(name, "timekeepr.db", previousName, 1)
		if got := string(read(t, filepath.Join(dir, kept))); got != content {
			t.Errorf("%s = %q", kept, got)
		}
	}
	if n := count(t, filepath.Join(dir, "timekeepr.db"), "SELECT count(*) FROM organizations"); n != 2 {
		t.Error(n)
	}
}

// A WAL without its database must not be applied to the restored one.
func TestRestoreSetsAsideAnOrphanedWAL(t *testing.T) {
	_, file := seeded(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "timekeepr.db-wal"), []byte("orphan"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := Restore(ctx, dir, file, nil, now, yes)
	if err != nil {
		t.Fatal(err)
	}
	if res.Previous != "" {
		t.Errorf("%+v", res)
	}
	if got := names(t, dir); !slices.Equal(got, []string{"timekeepr.db", previousName + "-wal", "timekeepr.lock"}) {
		t.Errorf("files %v", got)
	}
}

func TestRestoreStopsWhenTheCurrentDatabaseIsInUse(t *testing.T) {
	dir, file := seeded(t)
	live := filepath.Join(dir, "timekeepr.db")
	// Another process reads an old snapshot while the WAL grows.
	other, err := sql.Open("sqlite", "file:"+live+"?_journal_mode=WAL")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	reader, err := other.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var n int
	if _, err := reader.ExecContext(ctx, "BEGIN"); err != nil {
		t.Fatal(err)
	}
	if err := reader.QueryRowContext(ctx, "SELECT count(*) FROM organizations").Scan(&n); err != nil {
		t.Fatal(err)
	}
	run(t, other, "UPDATE organizations SET name = 'Renamed' WHERE slug = 'later'")

	_, err = Restore(ctx, dir, file, nil, now, yes)
	wantError(t, err, "restore stopped: the database is in use")
	if _, err := os.Stat(filepath.Join(dir, previousName)); !os.IsNotExist(err) {
		t.Errorf("the database was moved: %v", err)
	}
	if n := count(t, live, "SELECT count(*) FROM organizations WHERE name = 'Renamed'"); n != 1 {
		t.Error("the other process lost its write")
	}
}

// An idle connection, such as a CLI command waiting at its prompt, does not
// make the checkpoint busy but would still write to the replaced database.
func TestRestoreStopsWhileAnIdleConnectionIsOpen(t *testing.T) {
	dir, file := seeded(t)
	other, err := sql.Open("sqlite", database.DSN(filepath.Join(dir, "timekeepr.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	run(t, other, "UPDATE organizations SET name = 'Renamed' WHERE slug = 'later'")

	_, err = Restore(ctx, dir, file, nil, now, yes)
	wantError(t, err, "restore stopped: the database is in use")
	if _, err := os.Stat(filepath.Join(dir, previousName)); !os.IsNotExist(err) {
		t.Errorf("the database was moved: %v", err)
	}
}
