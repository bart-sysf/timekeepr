package catalog

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/organization"
)

func checkTimezone(tz string) error {
	if tz != "" && tz != "Local" {
		if _, err := time.LoadLocation(tz); err == nil {
			return nil
		}
	}
	return fieldErr("timezone", "invalid")
}

// UpdateOrganizationTimezone changes the organization's timezone. A nil
// timezone, or the current one, is a no-op that keeps the version.
func (s *Service) UpdateOrganizationTimezone(ctx context.Context, orgID string, a Actor, version int64, timezone *string) (organization.Org, error) {
	now := s.now()
	var out organization.Org
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := q.GetOrganizationByID(ctx, orgID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := checkVersion(cur.Version, version); err != nil {
			return err
		}
		out = organization.Org{ID: cur.ID, Name: cur.Name, Slug: cur.Slug, Timezone: cur.Timezone, Archived: cur.ArchivedAt.Valid, Version: cur.Version}
		if timezone == nil {
			return nil
		}
		if err := checkTimezone(*timezone); err != nil {
			return err
		}
		if *timezone == cur.Timezone {
			return nil
		}
		if err := q.UpdateOrganizationTimezone(ctx, dbq.UpdateOrganizationTimezoneParams{Timezone: *timezone, UpdatedAt: stamp(now), ID: orgID}); err != nil {
			return err
		}
		out.Timezone, out.Version = *timezone, cur.Version+1
		return s.record(ctx, q, now, orgID, a, audit.OrganizationUpdated, "organization", orgID,
			diff(map[string]any{"timezone": cur.Timezone}, map[string]any{"timezone": *timezone}))
	})
	return out, err
}
