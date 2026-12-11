// Package database opens TimeKeepr's SQLite database, applies the embedded
// migrations and guards the data directory with an instance lock.
package database

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // registers the pure-Go "sqlite" driver

	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/lock"
)

// TimeLayout is the layout of every stored timestamp: UTC RFC 3339 text with
// milliseconds. Always format from time.Now().UTC() so the value ends in "Z".
const TimeLayout = "2006-01-02T15:04:05.000Z07:00"

var (
	// ErrLocked means another server holds the data directory.
	ErrLocked = errors.New("database: another TimeKeepr server is using the data directory")
	// ErrSchemaTooNew means the database was migrated by a newer TimeKeepr.
	ErrSchemaTooNew = errors.New("database: schema is newer than this TimeKeepr supports")
	// ErrPreUpgradeBackup means the backup before a schema upgrade failed, so
	// the database was not migrated.
	ErrPreUpgradeBackup = errors.New("database: pre-upgrade backup failed")
)

// UpgradeHook runs before the migrations bring an existing database from
// schema version from to version to. An error stops the upgrade.
type UpgradeHook func(ctx context.Context, db *sql.DB, from, to int64) error

// Option changes how Open and OpenCLI open the database.
type Option func(*options)

type options struct{ beforeUpgrade UpgradeHook }

// BeforeUpgrade runs h before an existing database is migrated.
func BeforeUpgrade(h UpgradeHook) Option { return func(o *options) { o.beforeUpgrade = h } }

func hookOf(opts []Option) UpgradeHook {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o.beforeUpgrade
}

type preUpgradeError struct {
	from, to int64
	err      error
}

func (e *preUpgradeError) Error() string {
	return fmt.Sprintf("%v, schema %d not upgraded to %d: %v", ErrPreUpgradeBackup, e.from, e.to, e.err)
}
func (e *preUpgradeError) Is(target error) bool { return target == ErrPreUpgradeBackup }
func (e *preUpgradeError) Unwrap() error        { return e.err }

type lockedError struct{ dir string }

func (e *lockedError) Error() string {
	return "database: another TimeKeepr server is using " + e.dir
}
func (e *lockedError) Is(target error) bool { return target == ErrLocked }

// SchemaTooNewError reports the database's and the binary's schema versions.
type SchemaTooNewError struct {
	Database  int64
	Supported int64
}

func (e *SchemaTooNewError) Error() string {
	return fmt.Sprintf("database: schema version %d is newer than this TimeKeepr supports (%d); upgrade TimeKeepr",
		e.Database, e.Supported)
}
func (e *SchemaTooNewError) Is(target error) bool { return target == ErrSchemaTooNew }

// SchemaMismatchError means a CLI command met a running server's database
// whose schema version differs from this binary's newest migration.
type SchemaMismatchError struct {
	Database int64
	Binary   int64
}

func (e *SchemaMismatchError) Error() string {
	return fmt.Sprintf("database schema version %d does not match this binary (%d); run the same TimeKeepr version as the server",
		e.Database, e.Binary)
}

//go:embed migrations/*.sql
var migrations embed.FS

// DB is an open database holding the data directory's lock.
type DB struct {
	sql  *sql.DB
	lock *lock.Lock
}

// Open creates the data directory (0700), takes the instance lock, creates
// the database file (0600), applies migrations and ensures the instance row.
func Open(ctx context.Context, dataDir string, opts ...Option) (*DB, error) {
	dir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("database: create data directory: %w", err)
	}
	held, err := lock.Acquire(filepath.Join(dir, "timekeepr.lock"))
	if err != nil {
		if errors.Is(err, lock.ErrLocked) {
			return nil, &lockedError{dir: dataDir}
		}
		return nil, fmt.Errorf("database: %w", err)
	}
	db, err := openLocked(ctx, filepath.Join(dir, "timekeepr.db"), hookOf(opts))
	if err != nil {
		_ = held.Release()
		return nil, err
	}
	return &DB{sql: db, lock: held}, nil
}

// OpenCLI opens the database for a CLI command. When the instance lock is
// free it behaves like Open and holds the lock until Close. When a server
// holds the lock, it opens the existing database without the lock, and only if
// the schema version equals this binary's newest migration.
func OpenCLI(ctx context.Context, dataDir string, opts ...Option) (*DB, error) {
	dir, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("database: create data directory: %w", err)
	}
	path := filepath.Join(dir, "timekeepr.db")
	held, err := lock.Acquire(filepath.Join(dir, "timekeepr.lock"))
	if err == nil {
		db, err := openLocked(ctx, path, hookOf(opts))
		if err != nil {
			_ = held.Release()
			return nil, err
		}
		return &DB{sql: db, lock: held}, nil
	}
	if !errors.Is(err, lock.ErrLocked) {
		return nil, fmt.Errorf("database: %w", err)
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("no database in %s", dataDir)
	}
	db, err := sql.Open("sqlite", DSN(path))
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	db.SetMaxOpenConns(4)
	provider, newest, err := newProvider(db)
	if err == nil {
		var current int64
		if current, err = provider.GetDBVersion(ctx); err == nil && current != newest {
			err = &SchemaMismatchError{Database: current, Binary: newest}
		}
	}
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &DB{sql: db}, nil
}

func openLocked(ctx context.Context, path string, hook UpgradeHook) (*sql.DB, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("database: create database file: %w", err)
	}
	if err := f.Close(); err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	db, err := sql.Open("sqlite", DSN(path))
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	db.SetMaxOpenConns(4)
	if err := migrate(ctx, db, hook); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := dbq.New(db).EnsureInstance(ctx, time.Now().UTC().Format(TimeLayout)); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("database: ensure instance: %w", err)
	}
	return db, nil
}

// DSN returns the connection string for the database file at path. Every
// pooled connection gets the same pragmas and transactions begin IMMEDIATE.
func DSN(path string) string {
	q := url.Values{}
	q.Set("_busy_timeout", "5000")
	q.Set("_foreign_keys", "on")
	q.Set("_journal_mode", "WAL")
	q.Set("_synchronous", "NORMAL")
	q.Set("_txlock", "immediate")
	u := url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}
	return u.String()
}

func newProvider(db *sql.DB) (*goose.Provider, int64, error) {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, 0, fmt.Errorf("database: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, sub)
	if err != nil {
		return nil, 0, fmt.Errorf("database: migrations: %w", err)
	}
	var newest int64
	for _, source := range provider.ListSources() {
		newest = max(newest, source.Version)
	}
	return provider, newest, nil
}

func migrate(ctx context.Context, db *sql.DB, hook UpgradeHook) error {
	provider, newest, err := newProvider(db)
	if err != nil {
		return err
	}
	current, err := provider.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("database: read schema version: %w", err)
	}
	if current > newest {
		return &SchemaTooNewError{Database: current, Supported: newest}
	}
	// A new database (version 0) has nothing to back up, and neither has one
	// whose first start stopped before it got its instance row.
	if hook != nil && current > 0 && current < newest {
		var instances int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM instance").Scan(&instances); err != nil {
			return fmt.Errorf("database: read instance: %w", err)
		}
		if instances > 0 {
			if err := hook(ctx, db, current, newest); err != nil {
				return &preUpgradeError{from: current, to: newest, err: err}
			}
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("database: migrate: %w", err)
	}
	return nil
}

// NewestVersion returns the newest embedded migration version.
func NewestVersion() int64 {
	// sql.Open only prepares a pool; reading the sources never connects.
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		panic(err) // the driver is registered above
	}
	defer db.Close()
	_, newest, err := newProvider(db)
	if err != nil {
		panic(err) // the migrations are embedded in the binary
	}
	return newest
}

// Migrate applies the embedded migrations to db. It refuses a database with a
// newer schema.
func Migrate(ctx context.Context, db *sql.DB) error { return migrate(ctx, db, nil) }

// SQL returns the connection pool.
func (d *DB) SQL() *sql.DB { return d.sql }

// Queries returns the generated query set.
func (d *DB) Queries() *dbq.Queries { return dbq.New(d.sql) }

// Tx runs fn in one transaction: it commits when fn returns nil and rolls back
// otherwise.
func (d *DB) Tx(ctx context.Context, fn func(q *dbq.Queries) error) error {
	return d.TxRaw(ctx, func(_ *sql.Tx, q *dbq.Queries) error { return fn(q) })
}

// TxRaw is Tx for the rare change that also needs a statement sqlc cannot
// generate, such as dropping a trigger.
func (d *DB) TxRaw(ctx context.Context, fn func(tx *sql.Tx, q *dbq.Queries) error) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("database: begin: %w", err)
	}
	if err := fn(tx, dbq.New(tx)); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("database: commit: %w", err)
	}
	return nil
}

// Ping checks that the database answers.
func (d *DB) Ping(ctx context.Context) error { return d.sql.PingContext(ctx) }

// Close closes the pool and releases the lock. It is safe to call twice.
func (d *DB) Close() error {
	if d == nil || d.sql == nil {
		return nil
	}
	err := d.sql.Close()
	if d.lock != nil {
		if lerr := d.lock.Release(); err == nil {
			err = lerr
		}
	}
	d.sql = nil
	return err
}
