package admin

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/backup"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// auditNoDeleteTrigger must equal the statement in 00002_access.sql. Deleting
// an organization is the only operation that removes audit events.
const auditNoDeleteTrigger = `CREATE TRIGGER audit_events_no_delete BEFORE DELETE ON audit_events
BEGIN
    SELECT RAISE(ABORT, 'audit_events is append-only');
END`

// Backup writes a verified backup to out and records it.
func (s *Service) Backup(ctx context.Context, out string) (backup.Info, error) {
	info, err := backup.Create(ctx, s.DB.SQL(), out)
	if err != nil {
		return info, err
	}
	return info, s.recordBackup(ctx, out, info)
}

// recordBackup runs after the copy, so a backup never holds its own event.
func (s *Service) recordBackup(ctx context.Context, out string, info backup.Info) error {
	now := s.Now()
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		return audit.Record(ctx, q, now, s.operator(audit.InstanceBackupCreated, "instance", nil, nil, map[string]any{
			"file": filepath.Base(out), "schema_version": info.SchemaVersion, "bytes": info.Bytes, "sha256": info.SHA256}))
	})
	if err != nil {
		return fmt.Errorf("backup written to %s but the audit event failed: %w", out, err)
	}
	return nil
}

// Plan is what deleting one organization removes.
type Plan struct {
	OrgID, Name, Slug string
	Counts            map[string]int64
}

// OrgDeletePlan checks that the organization may be deleted and counts its data.
func (s *Service) OrgDeletePlan(ctx context.Context, slug string) (Plan, error) {
	var plan Plan
	err := s.DB.Tx(ctx, func(q *dbq.Queries) (err error) {
		plan, err = orgDeletePlan(ctx, q, slug)
		return err
	})
	return plan, err
}

func orgDeletePlan(ctx context.Context, q *dbq.Queries, slug string) (Plan, error) {
	o, err := lookupOrg(ctx, q, slug)
	if err != nil {
		return Plan{}, err
	}
	if !o.ArchivedAt.Valid {
		return Plan{}, ruleErr("archive the organization first with: timekeepr org archive %s", slug)
	}
	c, err := q.CountOrganizationData(ctx, o.ID)
	if err != nil {
		return Plan{}, err
	}
	return Plan{OrgID: o.ID, Name: o.Name, Slug: o.Slug, Counts: map[string]int64{
		"customers": c.Customers, "projects": c.Projects, "work_types": c.WorkTypes, "routes": c.Routes,
		"time_entries": c.TimeEntries, "mileage_entries": c.MileageEntries, "memberships": c.Memberships,
		"api_tokens": c.ApiTokens, "annual_hours_targets": c.AnnualHoursTargets, "audit_events": c.AuditEvents}}, nil
}

// BackupForDelete writes the backup taken before a deletion. A backup that
// lacks the organization is removed.
func (s *Service) BackupForDelete(ctx context.Context, plan Plan, out string) (backup.Info, error) {
	info, err := backup.Create(ctx, s.DB.SQL(), out)
	if err != nil {
		return info, err
	}
	if !slices.ContainsFunc(info.Organizations, func(o backup.OrgRef) bool { return o.ID == plan.OrgID }) {
		_ = os.Remove(out)
		return info, ruleErr("the backup does not contain organization %s", plan.Slug)
	}
	return info, s.recordBackup(ctx, out, info)
}

// DeleteOrg purges the planned organization in one transaction. Users stay.
func (s *Service) DeleteOrg(ctx context.Context, plan Plan, backupFile string) error {
	now := s.Now()
	return s.DB.TxRaw(ctx, func(tx *sql.Tx, q *dbq.Queries) error {
		current, err := orgDeletePlan(ctx, q, plan.Slug)
		if err != nil {
			return err
		}
		if current.OrgID != plan.OrgID || !maps.Equal(current.Counts, plan.Counts) {
			return ruleErr("organization %s changed meanwhile; run the command again", plan.Slug)
		}
		id := plan.OrgID
		orgID := sql.NullString{String: id, Valid: true}
		// Children first, for the foreign keys.
		for _, purge := range []func(context.Context, string) error{
			q.PurgeIdempotencyKeys, q.PurgeTimeEntries, q.PurgeMileageEntries, q.PurgeProjectWorkTypeRules,
			q.PurgeRoutes, q.PurgeProjects, q.PurgeWorkTypes, q.PurgeCustomers,
		} {
			if err := purge(ctx, id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DROP TRIGGER audit_events_no_delete"); err != nil {
			return err
		}
		if err := q.PurgeAuditEvents(ctx, orgID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, auditNoDeleteTrigger); err != nil {
			return err
		}
		// Audit events reference tokens; tokens and targets reference memberships.
		for _, purge := range []func(context.Context, string) error{q.PurgeAPITokens, q.PurgeAnnualHoursTargets, q.PurgeMemberships, q.PurgeOrganization} {
			if err := purge(ctx, id); err != nil {
				return err
			}
		}
		return audit.Record(ctx, q, now, s.operator(audit.OrganizationDeleted, "organization", &id, nil, map[string]any{
			"name": plan.Name, "slug": plan.Slug, "backup": filepath.Base(backupFile), "counts": plan.Counts}))
	})
}
