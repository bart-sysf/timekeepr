package catalog

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/billability"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

// WorkTypeRef is the work type summary shown in a rule.
type WorkTypeRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

// Rule is one work type with the project's time-billability override.
type Rule struct {
	WorkType          WorkTypeRef `json:"work_type"`
	Override          *bool       `json:"override"`
	EffectiveBillable bool        `json:"effective_billable"`
}

// Rules are a project's work-type rules at one project version.
type Rules struct {
	ProjectVersion int64  `json:"project_version"`
	Items          []Rule `json:"items"`
}

func listRules(ctx context.Context, q *dbq.Queries, orgID string, project projectRow) (Rules, error) {
	rows, err := q.ListProjectRules(ctx, dbq.ListProjectRulesParams{ProjectID: project.ID, OrganizationID: orgID})
	if err != nil {
		return Rules{}, fmt.Errorf("catalog: list rules: %w", err)
	}
	out := Rules{ProjectVersion: project.Version, Items: make([]Rule, 0, len(rows))}
	for _, r := range rows {
		var override *bool
		if r.Override.Valid {
			override = ptr(r.Override.Int64 == 1)
		}
		out.Items = append(out.Items, Rule{
			WorkType:          WorkTypeRef{ID: r.ID, Name: r.Name, Archived: r.ArchivedAt.Valid},
			Override:          override,
			EffectiveBillable: billability.ResolveTime(project.TimeBillableDefault == 1, override, nil),
		})
	}
	return out, nil
}

// ListRules returns every active work type, plus archived ones that carry an
// override, with the project's override and the effective billability.
func (s *Service) ListRules(ctx context.Context, orgID, projectID string) (Rules, error) {
	q := s.DB.Queries()
	p, err := getProject(ctx, q, orgID, projectID)
	if err != nil {
		return Rules{}, err
	}
	return listRules(ctx, q, orgID, p)
}

// SetRule sets (true/false) or clears (null) a project's time-billability
// override for a work type. It increments the project's version.
func (s *Service) SetRule(ctx context.Context, orgID, projectID, workTypeID string, a Actor, version int64, billable Opt[bool]) (Rules, error) {
	now := s.now()
	var result Rules
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		p, err := getProject(ctx, q, orgID, projectID)
		if err != nil {
			return err
		}
		wt, err := getWorkType(ctx, q, orgID, workTypeID)
		if err != nil {
			return err
		}
		if !billable.Set {
			return fieldErr("billable", "required")
		}
		if err := CheckVersion(p.Version, version); err != nil {
			return err
		}
		if !billable.Null {
			if p.ArchivedAt.Valid {
				return ErrProjectArchived
			}
			if wt.ArchivedAt.Valid {
				return fieldErr("billable", "unavailable")
			}
		}
		var before any
		stored, err := q.GetProjectRule(ctx, dbq.GetProjectRuleParams{OrganizationID: orgID, ProjectID: projectID, WorkTypeID: workTypeID})
		switch {
		case err == nil:
			before = stored == 1
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		var after any
		if !billable.Null {
			after = billable.Value
		}
		if before == after {
			result, err = listRules(ctx, q, orgID, p)
			return err
		}
		action := audit.ProjectWorkTypeRuleClear
		if billable.Null {
			err = q.DeleteProjectRule(ctx, dbq.DeleteProjectRuleParams{OrganizationID: orgID, ProjectID: projectID, WorkTypeID: workTypeID})
		} else {
			action = audit.ProjectWorkTypeRuleSet
			err = q.UpsertProjectRule(ctx, dbq.UpsertProjectRuleParams{OrganizationID: orgID, ProjectID: projectID, WorkTypeID: workTypeID,
				TimeBillable: boolInt(billable.Value), At: stamp(now)})
		}
		if err != nil {
			return err
		}
		if err := q.BumpProjectVersion(ctx, dbq.BumpProjectVersionParams{At: stamp(now), Actor: a.UserID, Source: a.Source,
			OrganizationID: orgID, ID: projectID}); err != nil {
			return err
		}
		if err := s.record(ctx, q, now, orgID, a, action, "project", projectID,
			map[string]any{"work_type_id": workTypeID, "before": before, "after": after}); err != nil {
			return err
		}
		p, err = getProject(ctx, q, orgID, projectID)
		if err != nil {
			return err
		}
		result, err = listRules(ctx, q, orgID, p)
		return err
	})
	return result, err
}
