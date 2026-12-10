package entries

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// MaxTargetMinutes is every minute of a leap year.
const MaxTargetMinutes = 366 * 24 * 60

// Target is a member's annual hours target with the time registered against it.
type Target struct {
	User             UserRef `json:"user"`
	FormerMember     bool    `json:"former_member"`
	Year             int64   `json:"year"`
	TargetMinutes    int64   `json:"target_minutes"`
	ActualMinutes    int64   `json:"actual_minutes"`
	RemainingMinutes int64   `json:"remaining_minutes"`
	ProgressBP       int64   `json:"progress_bp"`
}

// Targets are the targets set for one year.
type Targets struct {
	Year  int64    `json:"year"`
	Items []Target `json:"items"`
}

func listTargets(ctx context.Context, q *dbq.Queries, orgID string, year int64, userID string) ([]Target, error) {
	rows, err := q.ListAnnualHoursTargets(ctx, dbq.ListAnnualHoursTargetsParams{OrganizationID: orgID, Year: year, UserID: optional(userID)})
	if err != nil {
		return nil, fmt.Errorf("entries: targets: %w", err)
	}
	out := make([]Target, 0, len(rows))
	for _, r := range rows {
		out = append(out, Target{User: UserRef{ID: r.UserID, DisplayName: r.DisplayName}, FormerMember: r.RemovedAt.Valid, Year: r.Year,
			TargetMinutes: r.TargetMinutes, ActualMinutes: r.ActualMinutes,
			RemainingMinutes: max(0, r.TargetMinutes-r.ActualMinutes), ProgressBP: basisPoints(r.ActualMinutes, r.TargetMinutes)})
	}
	slices.SortFunc(out, func(a, b Target) int {
		return cmp.Or(compareNames(a.User.DisplayName, b.User.DisplayName), cmp.Compare(a.User.ID, b.User.ID))
	})
	return out, nil
}

// Targets returns the year's targets that acc may read.
func (s *Service) Targets(ctx context.Context, orgID string, acc Access, year int64, userID string) (Targets, error) {
	userID, err := acc.user(userID)
	if err != nil {
		return Targets{}, err
	}
	items, err := listTargets(ctx, s.DB.Queries(), orgID, year, userID)
	if err != nil {
		return Targets{}, err
	}
	return Targets{Year: year, Items: items}, nil
}

// SetTarget creates or replaces the target of anyone with a membership row,
// former members included. An unchanged value writes nothing.
func (s *Service) SetTarget(ctx context.Context, orgID string, a catalog.Actor, userID string, year int64, minutes *int64) (Target, error) {
	if a.TokenID != "" {
		return Target{}, ErrForbidden
	}
	switch {
	case minutes == nil:
		return Target{}, fieldErr("target_minutes", "required")
	case *minutes < 1 || *minutes > MaxTargetMinutes:
		return Target{}, fieldErr("target_minutes", "range")
	}
	now := s.now()
	var out Target
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		if _, err := q.GetMembership(ctx, dbq.GetMembershipParams{OrganizationID: orgID, UserID: userID}); err != nil {
			return notFound(err)
		}
		current, err := q.GetAnnualHoursTarget(ctx, dbq.GetAnnualHoursTargetParams{OrganizationID: orgID, UserID: userID, Year: year})
		var before any
		switch {
		case err == nil:
			before = current
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		if before != any(*minutes) {
			if err := q.UpsertAnnualHoursTarget(ctx, dbq.UpsertAnnualHoursTargetParams{OrganizationID: orgID, UserID: userID, Year: year,
				TargetMinutes: *minutes, CreatedAt: stamp(now), CreatedBy: a.UserID, UpdatedAt: stamp(now), UpdatedBy: a.UserID}); err != nil {
				return err
			}
			if err := record(ctx, q, now, orgID, a, audit.AnnualHoursTargetSet, "user", userID,
				map[string]any{"year": year, "before": before, "after": *minutes}); err != nil {
				return err
			}
		}
		items, err := listTargets(ctx, q, orgID, year, userID)
		if err != nil {
			return err
		}
		out = items[0]
		return nil
	})
	if err != nil {
		return Target{}, err
	}
	return out, nil
}

// RemoveTarget removes a target.
func (s *Service) RemoveTarget(ctx context.Context, orgID string, a catalog.Actor, userID string, year int64) error {
	if a.TokenID != "" {
		return ErrForbidden
	}
	now := s.now()
	return s.DB.Tx(ctx, func(q *dbq.Queries) error {
		before, err := q.GetAnnualHoursTarget(ctx, dbq.GetAnnualHoursTargetParams{OrganizationID: orgID, UserID: userID, Year: year})
		if err != nil {
			return notFound(err)
		}
		if err := q.DeleteAnnualHoursTarget(ctx, dbq.DeleteAnnualHoursTargetParams{OrganizationID: orgID, UserID: userID, Year: year}); err != nil {
			return err
		}
		return record(ctx, q, now, orgID, a, audit.AnnualHoursTargetRemoved, "user", userID,
			map[string]any{"year": year, "before": before, "after": nil})
	})
}
