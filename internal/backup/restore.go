package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/lock"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

// ErrCancelled means the operator did not confirm the restore.
var ErrCancelled = errors.New("restore cancelled")

// RestoreResult reports what a restore did. Previous is empty when there was no
// database to keep.
type RestoreResult struct {
	Input           string
	Previous        string
	SessionsRevoked int64
	TokensRevoked   int64
	BackupSchema    int64
	Schema          int64
}

// Names of the files in the data directory.
const (
	databaseName  = "timekeepr.db"
	restoringName = databaseName + ".restoring"
	incomingName  = databaseName + ".incoming"
)

// sidecars are the files SQLite keeps next to a database. A leftover one would
// be applied to whatever database takes that name next.
var sidecars = []string{"-wal", "-shm", "-journal"}

// Restore replaces dataDir's database with the backup in, or with the one read
// from stdin when in is "-". The server must be stopped. confirm gets a summary
// and returns false to cancel. The replaced database is never deleted.
func Restore(ctx context.Context, dataDir, in string, stdin io.Reader, now time.Time, confirm func(summary string) bool) (RestoreResult, error) {
	var res RestoreResult
	dir, err := filepath.Abs(dataDir)
	if err != nil {
		return res, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return res, fmt.Errorf("create data directory: %w", err)
	}
	held, err := lock.Acquire(filepath.Join(dir, "timekeepr.lock"))
	if errors.Is(err, lock.ErrLocked) {
		return res, fmt.Errorf("stop the server before restoring; another TimeKeepr server is using %s", dataDir)
	}
	if err != nil {
		return res, err
	}
	defer func() { _ = held.Release() }()

	live := filepath.Join(dir, databaseName)
	restoring := filepath.Join(dir, restoringName)
	incoming := filepath.Join(dir, incomingName)
	written := []string{live, restoring}
	if in == "-" {
		if err := receive(incoming, stdin); err != nil {
			return res, fmt.Errorf("read backup from standard input: %w", err)
		}
		// A WAL-mode upload gets sidecars when it is read.
		defer removeDatabase(incoming)
		res.Input = incoming
	} else {
		written = append(written, incoming)
		if res.Input, err = filepath.Abs(in); err != nil {
			return res, err
		}
	}

	if _, err := os.Stat(res.Input); errors.Is(err, fs.ErrNotExist) {
		return res, fmt.Errorf("%s does not exist", res.Input)
	} else if err != nil {
		return res, err
	}
	for _, path := range written {
		if sameFile(res.Input, path) {
			return res, errors.New("the input is the current database")
		}
	}
	info, err := Verify(ctx, res.Input)
	if err != nil {
		return res, err
	}
	res.BackupSchema, res.Schema = info.SchemaVersion, database.NewestVersion()
	if res.BackupSchema > res.Schema {
		return res, fmt.Errorf("the backup has schema version %d, newer than this TimeKeepr supports (%d); upgrade TimeKeepr first",
			res.BackupSchema, res.Schema)
	}
	if !confirm(summary(res.Input, info, live)) {
		return res, ErrCancelled
	}

	if res.SessionsRevoked, res.TokensRevoked, err = prepare(ctx, res, restoring, now); err != nil {
		removeDatabase(restoring)
		return res, err
	}
	// From here an interrupt must not stop the swap halfway.
	ctx = context.WithoutCancel(ctx)
	if res.Previous, err = setAside(ctx, live, now); err == nil {
		if err = os.Rename(restoring, live); err == nil {
			err = syncDir(dir)
		}
	}
	if err != nil {
		return res, fmt.Errorf("restore stopped: %w; files in %s: %s", err, dir, listFiles(dir))
	}
	return res, nil
}

func summary(input string, info Info, live string) string {
	slugs := make([]string, 0, len(info.Organizations))
	for _, o := range info.Organizations {
		slugs = append(slugs, o.Slug)
	}
	orgs := "none"
	if len(slugs) > 0 {
		orgs = strings.Join(slugs, ", ")
	}
	return fmt.Sprintf("Restore %s (schema version %d, organizations: %s) over %s?", input, info.SchemaVersion, orgs, live)
}

// receive streams an uploaded backup into path.
func receive(path string, from io.Reader) error {
	removeDatabase(path)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, from)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// sameFile reports whether the existing file input is the file at path.
func sameFile(input, path string) bool {
	a, errA := filepath.EvalSymlinks(input)
	b, errB := filepath.EvalSymlinks(path)
	if errA != nil || errB != nil {
		return false
	}
	if a == b {
		return true
	}
	sa, errA := os.Stat(a)
	sb, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(sa, sb)
}

func removeDatabase(path string) {
	_ = os.Remove(path)
	for _, suffix := range sidecars {
		_ = os.Remove(path + suffix)
	}
}

// prepare copies the backup to restoring, migrates it, revokes every session
// and API token and records the restore, leaving everything in the one file.
func prepare(ctx context.Context, res RestoreResult, restoring string, now time.Time) (sessions, apiTokens int64, err error) {
	removeDatabase(restoring)
	if err := createEmpty(restoring); err != nil {
		return 0, 0, err
	}
	source, err := openReadOnly(res.Input)
	if err != nil {
		return 0, 0, err
	}
	err = vacuumInto(ctx, source, restoring)
	_ = source.Close()
	if err != nil {
		return 0, 0, fmt.Errorf("copy backup: %w", err)
	}

	db, err := sql.Open("sqlite", database.DSN(restoring))
	if err != nil {
		return 0, 0, err
	}
	db.SetMaxOpenConns(1)
	defer func() {
		if cerr := db.Close(); err == nil {
			err = cerr
		}
	}()
	if err := database.Migrate(ctx, db); err != nil {
		return 0, 0, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = tx.Rollback() }()
	q := dbq.New(tx)
	at := sql.NullString{String: now.UTC().Format(database.TimeLayout), Valid: true}
	if sessions, err = q.RevokeAllSessions(ctx, at); err != nil {
		return 0, 0, fmt.Errorf("revoke sessions: %w", err)
	}
	if apiTokens, err = tokens.RevokeAll(ctx, q, at.String); err != nil {
		return 0, 0, fmt.Errorf("revoke API tokens: %w", err)
	}
	if err := audit.Record(ctx, q, now, audit.Event{
		ActorKind: audit.ActorOperator, Source: audit.SourceCLI, Action: audit.InstanceRestored, ResourceType: "instance",
		Changes: map[string]any{"file": filepath.Base(res.Input), "backup_schema_version": res.BackupSchema,
			"schema_version": res.Schema, "sessions_revoked": sessions, "tokens_revoked": apiTokens},
	}); err != nil {
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	return sessions, apiTokens, checkpoint(ctx, db)
}

var errBusy = errors.New("the database is in use by another process")

// checkpoint moves the whole WAL into the database file and empties it.
func checkpoint(ctx context.Context, db *sql.DB) error {
	var busy, log, done int
	if err := db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &log, &done); err != nil {
		return err
	}
	if busy != 0 {
		return errBusy
	}
	return nil
}

// sqliteHeader starts every SQLite database file.
const sqliteHeader = "SQLite format 3\x00"

// settle folds the WAL of the current database into its file. damaged means the
// file cannot be opened or checkpointed, so it must be kept exactly as it is.
func settle(ctx context.Context, path string) (damaged bool, err error) {
	// Check the header first: opening a garbage file can discard its WAL.
	f, err := os.Open(path)
	if err != nil {
		return true, nil
	}
	header := make([]byte, len(sqliteHeader))
	_, err = io.ReadFull(f, header)
	_ = f.Close()
	if err != nil || string(header) != sqliteHeader {
		return true, nil
	}
	db, err := sql.Open("sqlite", database.DSN(path))
	if err != nil {
		return true, nil
	}
	db.SetMaxOpenConns(1)
	err = checkpoint(ctx, db)
	cerr := db.Close()
	var coded interface{ Code() int }
	switch {
	// 5 is SQLITE_BUSY and 6 SQLITE_LOCKED: in use, not damaged.
	case errors.Is(err, errBusy), errors.As(err, &coded) && (coded.Code()&0xff == 5 || coded.Code()&0xff == 6):
		return false, errBusy
	case err != nil || cerr != nil:
		return true, nil
	}
	// SQLite removes both files when the last connection closes, so either one
	// left means another process, even an idle one, still has the database open.
	if exists(path+"-wal") || exists(path+"-shm") {
		return false, errBusy
	}
	return false, nil
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

// setAside renames the current database next to itself and returns its new
// name, empty when there was no database.
func setAside(ctx context.Context, live string, now time.Time) (string, error) {
	previous := live + ".before-restore-" + now.UTC().Format("20060102T150405Z")
	for _, suffix := range append([]string{""}, sidecars...) {
		if exists(previous + suffix) {
			return "", fmt.Errorf("%s already exists", previous+suffix)
		}
	}
	move := func(suffix string) error {
		if !exists(live + suffix) {
			return nil
		}
		return os.Rename(live+suffix, previous+suffix)
	}
	hadDatabase := exists(live)
	// Without a database, or with a damaged one, the sidecars are kept with it.
	keepSidecars := true
	if hadDatabase {
		damaged, err := settle(ctx, live)
		if err != nil {
			return "", err
		}
		keepSidecars = damaged
		if err := move(""); err != nil {
			return "", err
		}
	}
	for _, suffix := range sidecars {
		if keepSidecars {
			if err := move(suffix); err != nil {
				return previous, err
			}
		} else if err := os.Remove(live + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return previous, err
		}
	}
	if !hadDatabase {
		return "", nil
	}
	return previous, nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}

// listFiles names the database files present, for the report of a restore that
// stopped halfway.
func listFiles(dir string) string {
	matches, err := filepath.Glob(filepath.Join(dir, databaseName+"*"))
	if err != nil || len(matches) == 0 {
		return "none"
	}
	for i := range matches {
		matches[i] = filepath.Base(matches[i])
	}
	return strings.Join(matches, ", ")
}
