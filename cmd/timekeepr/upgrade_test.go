package main

import (
	"bytes"
	"context"
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bart-sysf/timekeepr/internal/backup"
	"github.com/bart-sysf/timekeepr/internal/database"
)

func rawDB(t *testing.T, dir string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", database.DSN(filepath.Join(dir, "timekeepr.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func count(t *testing.T, db *sql.DB, query string) (n int64) {
	t.Helper()
	if err := db.QueryRow(query).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

const (
	schemaQuery = "SELECT max(version_id) FROM goose_db_version"
	auditQuery  = "SELECT count(*) FROM audit_events"
)

// oldSchema returns a data directory with one organization at schema 5, one
// migration behind this binary, and what "org list" printed for it.
func oldSchema(t *testing.T) (dir, orgList string) {
	t.Helper()
	dir = t.TempDir()
	mustCLI(t, dir, "", "org", "create", "--name", "Example Org", "--slug", "example", "--timezone", "UTC")
	orgList = mustCLI(t, dir, "", "org", "list")
	db := rawDB(t, dir)
	for _, stmt := range []string{"DROP TABLE annual_hours_targets", "DELETE FROM goose_db_version WHERE version_id = 6"} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return dir, orgList
}

func serveEnv(t *testing.T, dir, backups string) (string, []string) {
	t.Helper()
	addr := freeAddr(t)
	return addr, []string{"TIMEKEEPR_DEV=true", "TIMEKEEPR_LISTEN=" + addr, "TIMEKEEPR_DATA_DIR=" + dir,
		"TIMEKEEPR_LOG_FORMAT=json", "TIMEKEEPR_BACKUP_DIR=" + backups}
}

func TestServeBacksUpBeforeUpgrading(t *testing.T) {
	dir, _ := oldSchema(t)
	before := count(t, rawDB(t, dir), auditQuery)
	backups := filepath.Join(t.TempDir(), "backups")
	if err := os.Mkdir(backups, 0o700); err != nil {
		t.Fatal(err)
	}
	addr, env := serveEnv(t, dir, backups)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out, errb bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- run(ctx, []string{"serve"}, env, nil, &out, &errb) }()
	ready := false
	for range 100 {
		if resp, err := http.Get("http://" + addr + "/readyz"); err == nil {
			ready = resp.StatusCode == 200
			_ = resp.Body.Close()
			if ready {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	cancel()
	select {
	case code := <-done:
		if code != 0 || !ready {
			t.Fatalf("ready %v, exit %d: %s", ready, code, errb.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop")
	}

	files, err := os.ReadDir(backups)
	if err != nil {
		t.Fatal(err)
	}
	name := regexp.MustCompile(`^timekeepr-pre-upgrade-5-to-6-\d{8}T\d{6}Z\.sqlite$`)
	if len(files) != 1 || !name.MatchString(files[0].Name()) {
		t.Fatalf("backup files %v", files)
	}
	path := filepath.Join(backups, files[0].Name())
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm() != 0o600 {
		t.Errorf("mode %o, want 600", st.Mode().Perm())
	}
	info, err := backup.Verify(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if info.SchemaVersion != 5 || len(info.Organizations) != 1 || info.Organizations[0].Slug != "example" {
		t.Errorf("backup %+v, want schema 5 with the example organization", info)
	}
	for _, want := range []string{`"level":"INFO"`, `"msg":"pre-upgrade backup written"`, `"path":"` + path + `"`,
		`"from_schema":5`, `"to_schema":6`, `"bytes":`, `"sha256":"` + info.SHA256 + `"`} {
		if !strings.Contains(errb.String(), want) {
			t.Errorf("log lacks %s: %s", want, errb.String())
		}
	}
	if after := count(t, rawDB(t, dir), auditQuery); after != before {
		t.Errorf("audit events %d, want %d", after, before)
	}
}

func TestServeRefusesToUpgradeWithoutABackup(t *testing.T) {
	dir, _ := oldSchema(t)
	missing := filepath.Join(t.TempDir(), "missing")
	_, env := serveEnv(t, dir, missing)
	var errb bytes.Buffer
	code := run(context.Background(), []string{"serve"}, env, nil, nil, &errb)
	want := "database: pre-upgrade backup failed, schema 5 not upgraded to 6: directory of " +
		filepath.Join(missing, "timekeepr-pre-upgrade-5-to-6-")
	if code != 1 || !strings.Contains(errb.String(), want) {
		t.Fatalf("code %d err %q", code, errb.String())
	}
	if v := count(t, rawDB(t, dir), schemaQuery); v != 5 {
		t.Errorf("schema %d, want 5", v)
	}
}

func TestCLIBacksUpBeforeUpgrading(t *testing.T) {
	dir, orgList := oldSchema(t)
	backups := t.TempDir()
	var out, errb bytes.Buffer
	code := run(context.Background(), []string{"org", "list"},
		[]string{"TIMEKEEPR_DATA_DIR=" + dir, "TIMEKEEPR_BACKUP_DIR=" + backups}, strings.NewReader(""), &out, &errb)
	if code != 0 || out.String() != orgList {
		t.Fatalf("code %d out %q (want %q) err %q", code, out.String(), orgList, errb.String())
	}
	line := regexp.MustCompile(`^pre-upgrade backup written to ` + regexp.QuoteMeta(backups) +
		`/timekeepr-pre-upgrade-5-to-6-\d{8}T\d{6}Z\.sqlite \(schema 5 to 6, \d+ KB, sha256 [0-9a-f]{64}\)\n$`)
	if !line.MatchString(errb.String()) {
		t.Errorf("stderr %q", errb.String())
	}
}

func TestCLIRefusesToUpgradeWithoutABackup(t *testing.T) {
	dir, _ := oldSchema(t)
	missing := filepath.Join(t.TempDir(), "missing")
	var out, errb bytes.Buffer
	code := run(context.Background(), []string{"org", "list"},
		[]string{"TIMEKEEPR_DATA_DIR=" + dir, "TIMEKEEPR_BACKUP_DIR=" + missing}, strings.NewReader(""), &out, &errb)
	if code != 1 || out.Len() != 0 ||
		!strings.HasPrefix(errb.String(), "timekeepr: database: pre-upgrade backup failed, schema 5 not upgraded to 6: ") {
		t.Fatalf("code %d out %q err %q", code, out.String(), errb.String())
	}
	if v := count(t, rawDB(t, dir), schemaQuery); v != 5 {
		t.Errorf("schema %d, want 5", v)
	}
}

func TestPreUpgradeBackupKeepsAnExistingFile(t *testing.T) {
	dir, _ := oldSchema(t)
	backups := t.TempDir()
	now := func() time.Time { return time.Date(2027, 1, 15, 2, 15, 0, 0, time.UTC) }
	var reported []string
	hook := preUpgradeBackup(backups, now, func(path string, _ backup.Info, _, _ int64) {
		reported = append(reported, path)
	})
	db := rawDB(t, dir)
	if err := hook(context.Background(), db, 5, 6); err != nil {
		t.Fatal(err)
	}
	err := hook(context.Background(), db, 5, 6)
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second call: %v", err)
	}
	want := filepath.Join(backups, "timekeepr-pre-upgrade-5-to-6-20270115T021500Z.sqlite")
	if len(reported) != 1 || reported[0] != want {
		t.Fatalf("reported %v, want only %s", reported, want)
	}
	if _, err := backup.Verify(context.Background(), want); err != nil {
		t.Errorf("the first backup should stay: %v", err)
	}
}
