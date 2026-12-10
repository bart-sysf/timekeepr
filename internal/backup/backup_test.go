package backup

import (
	"context"
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/database"
)

var ctx = context.Background()

// instance opens a fresh instance with two organizations and enough audit rows
// to fill several pages.
func instance(t *testing.T, dir string) *database.DB {
	t.Helper()
	db, err := database.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, slug := range []string{"sample", "example"} {
		run(t, db.SQL(), `INSERT INTO organizations (id, name, slug, timezone, created_at, updated_at)
			VALUES (?, ?, ?, 'Europe/Amsterdam', '2026-01-01T00:00:00.000Z', '2026-01-01T00:00:00.000Z')`,
			"org-"+slug, strings.ToUpper(slug), slug)
	}
	run(t, db.SQL(), `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 2000)
		INSERT INTO audit_events (id, occurred_at, actor_kind, source, action, resource_type)
		SELECT printf('event-%06d', i), '2026-01-01T00:00:00.000Z', 'operator', 'cli', 'user.created', 'user' FROM n`)
	return db
}

func run(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

// rawDB writes a SQLite file with the given statements.
func rawDB(t *testing.T, statements ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "raw.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range statements {
		run(t, db, s)
	}
	return path
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func wantError(t *testing.T, err error, prefix string) {
	t.Helper()
	if err == nil || !strings.HasPrefix(err.Error(), prefix) {
		t.Errorf("error %v, want prefix %q", err, prefix)
	}
}

func TestFormatSize(t *testing.T) {
	for bytes, want := range map[int64]string{
		1234567: "1.2 MB", 2048: "2 KB", 1: "1 KB", 999_999: "977 KB", 1 << 20: "1.0 MB",
	} {
		if got := formatSize(bytes); got != want {
			t.Errorf("formatSize(%d) = %q, want %q", bytes, got, want)
		}
	}
}

func TestCreate(t *testing.T) {
	db := instance(t, t.TempDir())
	dir := t.TempDir()
	// The name needs escaping in a file: URI.
	out := filepath.Join(dir, "a b?#%20.sqlite")
	info, err := Create(ctx, db.SQL(), out)
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	if info.SchemaVersion != database.NewestVersion() || info.Bytes != st.Size() || len(info.SHA256) != 64 {
		t.Errorf("%+v", info)
	}
	want := []OrgRef{{"org-example", "example", "EXAMPLE"}, {"org-sample", "sample", "SAMPLE"}}
	if !slices.Equal(info.Organizations, want) {
		t.Errorf("organizations %+v", info.Organizations)
	}
	if got := names(t, dir); len(got) != 1 {
		t.Errorf("verification left files behind: %v", got)
	}

	_, err = Create(ctx, db.SQL(), out)
	wantError(t, err, out+" already exists")
	if _, err := os.Stat(out); err != nil {
		t.Error("the existing file was removed")
	}
	missing := filepath.Join(dir, "no", "b.sqlite")
	_, err = Create(ctx, db.SQL(), missing)
	wantError(t, err, "directory of "+missing+" does not exist")

	// A failure after creating the file removes it.
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	failed := filepath.Join(dir, "failed.sqlite")
	if _, err := Create(cancelled, db.SQL(), failed); err == nil {
		t.Fatal("no error")
	}
	if _, err := os.Stat(failed); !os.IsNotExist(err) {
		t.Errorf("failed backup kept: %v", err)
	}
}

func corrupt(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	var pages, size int64
	if err := db.QueryRow("PRAGMA page_count").Scan(&pages); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("PRAGMA page_size").Scan(&size); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY, fs.FileMode(0o600))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteAt([]byte(strings.Repeat("\xff", 64)), (pages-1)*size+100); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRejects(t *testing.T) {
	text := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(text, []byte(strings.Repeat("not a database\n", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Verify(ctx, text)
	wantError(t, err, "not a TimeKeepr backup: not a SQLite database")

	_, err = Verify(ctx, rawDB(t, "CREATE TABLE other (id INTEGER)"))
	wantError(t, err, "not a TimeKeepr backup: missing table instance")

	_, err = Verify(ctx, rawDB(t, "CREATE TABLE instance (id INTEGER)", "INSERT INTO instance VALUES (1)"))
	wantError(t, err, "not a TimeKeepr backup: missing table goose_db_version")

	_, err = Verify(ctx, rawDB(t, "CREATE TABLE instance (id INTEGER)",
		"CREATE TABLE goose_db_version (version_id INTEGER, is_applied INTEGER)"))
	wantError(t, err, "not a TimeKeepr backup: no instance row")

	_, err = Verify(ctx, rawDB(t, "CREATE TABLE parent (id INTEGER PRIMARY KEY)",
		"CREATE TABLE child (parent_id INTEGER REFERENCES parent (id))", "INSERT INTO child VALUES (7)"))
	wantError(t, err, "backup has foreign key violations in child")

	db := instance(t, t.TempDir())
	damaged := filepath.Join(t.TempDir(), "damaged.sqlite")
	if _, err := Create(ctx, db.SQL(), damaged); err != nil {
		t.Fatal(err)
	}
	corrupt(t, damaged)
	_, err = Verify(ctx, damaged)
	wantError(t, err, "backup failed the integrity check")

	missing := filepath.Join(t.TempDir(), "missing.sqlite")
	_, err = Verify(ctx, missing)
	wantError(t, err, missing+" does not exist")
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Error("verify created the file")
	}
}
