package main

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"time"

	"github.com/bart-sysf/timekeepr/internal/backup"
	"github.com/bart-sysf/timekeepr/internal/database"
)

// preUpgradeBackup returns the hook that writes a verified backup to dir
// before an existing database is migrated, then calls report.
func preUpgradeBackup(dir string, now func() time.Time,
	report func(path string, info backup.Info, from, to int64)) database.UpgradeHook {
	return func(ctx context.Context, db *sql.DB, from, to int64) error {
		name := fmt.Sprintf("timekeepr-pre-upgrade-%d-to-%d-%s.sqlite", from, to, now().UTC().Format("20060102T150405Z"))
		path := filepath.Join(dir, name)
		info, err := backup.Create(ctx, db, path)
		if err != nil {
			return err
		}
		report(path, info, from, to)
		return nil
	}
}
