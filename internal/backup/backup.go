// Package backup writes, verifies and restores copies of the database. It never
// copies the files of a live database: every copy is made with VACUUM INTO.
package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
)

// OrgRef identifies an organization found in a backup.
type OrgRef struct{ ID, Slug, Name string }

// Info describes a verified backup.
type Info struct {
	SchemaVersion int64
	Bytes         int64
	SHA256        string
	Organizations []OrgRef
}

// Size is the file size for people.
func (i Info) Size() string { return formatSize(i.Bytes) }

// formatSize shows whole KB, rounded up, below 1 MB and one decimal above it.
func formatSize(n int64) string {
	if n < 1<<20 {
		return fmt.Sprintf("%d KB", (n+1023)/1024)
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}

// Create writes a consistent copy of db to the new file out, readable only by
// its owner, and verifies it. On failure it leaves no file behind.
func Create(ctx context.Context, db *sql.DB, out string) (info Info, err error) {
	path, err := filepath.Abs(out)
	if err != nil {
		return Info{}, err
	}
	if st, err := os.Stat(filepath.Dir(path)); errors.Is(err, fs.ErrNotExist) || (err == nil && !st.IsDir()) {
		return Info{}, fmt.Errorf("directory of %s does not exist", path)
	}
	if err := createEmpty(path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return Info{}, fmt.Errorf("%s already exists", path)
		}
		return Info{}, err
	}
	defer func() {
		if err != nil {
			_ = os.Remove(path)
		}
	}()
	if err := vacuumInto(ctx, db, path); err != nil {
		return Info{}, fmt.Errorf("write backup: %w", err)
	}
	return Verify(ctx, path)
}

// createEmpty creates path with mode 0600; it must not exist yet.
func createEmpty(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

// vacuumInto copies db into the existing empty file path.
func vacuumInto(ctx context.Context, db *sql.DB, path string) error {
	_, err := db.ExecContext(ctx, "VACUUM INTO ?", path)
	return err
}

// openReadOnly opens the database file at the absolute path without ever
// writing to it.
func openReadOnly(path string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&_busy_timeout=5000"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

var errNotSQLite = errors.New("not a TimeKeepr backup: not a SQLite database")

// Verify opens path read-only and checks that it is a sound TimeKeepr database.
func Verify(ctx context.Context, path string) (Info, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Info{}, err
	}
	if _, err := os.Stat(abs); errors.Is(err, fs.ErrNotExist) {
		return Info{}, fmt.Errorf("%s does not exist", abs)
	} else if err != nil {
		return Info{}, err
	}
	db, err := openReadOnly(abs)
	if err != nil {
		return Info{}, errNotSQLite
	}
	info, err := inspect(ctx, db)
	if cerr := db.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Info{}, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return Info{}, err
	}
	defer f.Close()
	sum := sha256.New()
	if info.Bytes, err = io.Copy(sum, f); err != nil {
		return Info{}, err
	}
	info.SHA256 = hex.EncodeToString(sum.Sum(nil))
	return info, nil
}

func inspect(ctx context.Context, db *sql.DB) (Info, error) {
	var info Info
	var cookie int64
	if err := db.QueryRowContext(ctx, "PRAGMA schema_version").Scan(&cookie); err != nil {
		if ctx.Err() != nil {
			return info, ctx.Err()
		}
		return info, errNotSQLite
	}
	if err := checkIntegrity(ctx, db); err != nil {
		return info, err
	}
	if err := checkForeignKeys(ctx, db); err != nil {
		return info, err
	}
	for _, table := range []string{"instance", "goose_db_version"} {
		ok, err := hasTable(ctx, db, table)
		if err != nil {
			return info, err
		}
		if !ok {
			return info, fmt.Errorf("not a TimeKeepr backup: missing table %s", table)
		}
	}
	var id int64
	if err := db.QueryRowContext(ctx, "SELECT id FROM instance").Scan(&id); err != nil || id != 1 {
		return info, errors.New("not a TimeKeepr backup: no instance row")
	}
	if err := db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied = 1").
		Scan(&info.SchemaVersion); err != nil {
		return info, fmt.Errorf("not a TimeKeepr backup: %w", err)
	}
	var err error
	info.Organizations, err = organizations(ctx, db)
	return info, err
}

func checkIntegrity(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, "PRAGMA integrity_check")
	if err != nil {
		return fmt.Errorf("backup failed the integrity check: %w", err)
	}
	defer rows.Close()
	var found []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return fmt.Errorf("backup failed the integrity check: %w", err)
		}
		found = append(found, line)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("backup failed the integrity check: %w", err)
	}
	if len(found) != 1 || found[0] != "ok" {
		first := "no result"
		if len(found) > 0 {
			first = found[0]
		}
		return fmt.Errorf("backup failed the integrity check: %s", first)
	}
	return nil
}

func checkForeignKeys(ctx context.Context, db *sql.DB) error {
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return fmt.Errorf("check foreign keys: %w", err)
	}
	defer rows.Close()
	if rows.Next() {
		var table, parent string
		var rowid, fkid sql.NullInt64
		if err := rows.Scan(&table, &rowid, &parent, &fkid); err != nil {
			return fmt.Errorf("check foreign keys: %w", err)
		}
		return fmt.Errorf("backup has foreign key violations in %s", table)
	}
	return rows.Err()
}

func hasTable(ctx context.Context, db *sql.DB, name string) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = ?", name).Scan(&n)
	return n > 0, err
}

// organizations lists the organizations, none for a schema from before them.
func organizations(ctx context.Context, db *sql.DB) ([]OrgRef, error) {
	if ok, err := hasTable(ctx, db, "organizations"); err != nil || !ok {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, "SELECT id, slug, name FROM organizations ORDER BY slug")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OrgRef
	for rows.Next() {
		var o OrgRef
		if err := rows.Scan(&o.ID, &o.Slug, &o.Name); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}
