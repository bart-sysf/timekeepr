package catalog

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

// WorkType is a work type as the API shows it.
type WorkType struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Archived    bool   `json:"archived"`
	Version     int64  `json:"version"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// WorkTypeInput creates a work type.
type WorkTypeInput struct{ Name, Description string }

// WorkTypePatch changes a work type; nil fields stay unchanged.
type WorkTypePatch struct{ Name, Description *string }

func workTypeFields(name, desc string) map[string]any {
	return map[string]any{"name": name, "description": desc}
}

type workTypeRow struct {
	ID          string
	Name        string
	Description string
	ArchivedAt  sql.NullString
	Version     int64
	CreatedAt   string
	UpdatedAt   string
}

func toWorkType(r workTypeRow) WorkType {
	return WorkType{ID: r.ID, Name: r.Name, Description: r.Description, Archived: r.ArchivedAt.Valid, Version: r.Version,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func getWorkType(ctx context.Context, q *dbq.Queries, orgID, id string) (workTypeRow, error) {
	r, err := q.GetWorkType(ctx, dbq.GetWorkTypeParams{OrganizationID: orgID, ID: id})
	if err != nil {
		return workTypeRow{}, notFound(err)
	}
	return workTypeRow(r), nil
}

// GetWorkType returns one work type of the organization.
func (s *Service) GetWorkType(ctx context.Context, orgID, id string) (WorkType, error) {
	r, err := getWorkType(ctx, s.DB.Queries(), orgID, id)
	if err != nil {
		return WorkType{}, err
	}
	return toWorkType(r), nil
}

// ListWorkTypes lists work types ordered by name.
func (s *Service) ListWorkTypes(ctx context.Context, orgID string, p ListParams) ([]WorkType, *int, error) {
	rows, err := s.DB.Queries().ListWorkTypes(ctx, dbq.ListWorkTypesParams{OrganizationID: orgID, Status: p.status(),
		RowLimit: p.limit() + 1, RowOffset: int64(p.Offset)})
	if err != nil {
		return nil, nil, fmt.Errorf("catalog: list work types: %w", err)
	}
	items := make([]WorkType, 0, len(rows))
	for _, r := range rows {
		items = append(items, toWorkType(workTypeRow(r)))
	}
	items, next := page(items, p)
	return items, next, nil
}

// CreateWorkType adds a work type.
func (s *Service) CreateWorkType(ctx context.Context, orgID string, a Actor, in WorkTypeInput) (WorkType, error) {
	name, err := validateName(in.Name)
	if err != nil {
		return WorkType{}, err
	}
	desc, err := cleanText("description", in.Description, 2000)
	if err != nil {
		return WorkType{}, err
	}
	id, now := ids.New(), s.now()
	err = s.DB.Tx(ctx, func(q *dbq.Queries) error {
		if err := q.InsertWorkType(ctx, dbq.InsertWorkTypeParams{ID: id, OrganizationID: orgID, Name: name, NameKey: nameKey(name),
			Description: desc, At: stamp(now), Actor: a.UserID, Source: a.Source}); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, audit.WorkTypeCreated, "work_type", id, created(workTypeFields(name, desc)))
	})
	if err != nil {
		return WorkType{}, err
	}
	return s.GetWorkType(ctx, orgID, id)
}

// UpdateWorkType changes an active work type.
func (s *Service) UpdateWorkType(ctx context.Context, orgID, id string, a Actor, version int64, p WorkTypePatch) (WorkType, error) {
	now := s.now()
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getWorkType(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := checkVersion(cur.Version, version); err != nil {
			return err
		}
		if cur.ArchivedAt.Valid {
			return ErrWorkTypeArchived
		}
		name, desc := cur.Name, cur.Description
		if p.Name != nil {
			if name, err = validateName(*p.Name); err != nil {
				return err
			}
		}
		if p.Description != nil {
			if desc, err = cleanText("description", *p.Description, 2000); err != nil {
				return err
			}
		}
		changes := diff(workTypeFields(cur.Name, cur.Description), workTypeFields(name, desc))
		if changes == nil {
			return nil
		}
		if err := q.UpdateWorkType(ctx, dbq.UpdateWorkTypeParams{Name: name, NameKey: nameKey(name), Description: desc, At: stamp(now),
			Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: id}); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, audit.WorkTypeUpdated, "work_type", id, changes)
	})
	if err != nil {
		return WorkType{}, err
	}
	return s.GetWorkType(ctx, orgID, id)
}

// ArchiveWorkType archives a work type; project rules for it stay.
func (s *Service) ArchiveWorkType(ctx context.Context, orgID, id string, a Actor, version int64) (WorkType, error) {
	return s.setWorkTypeArchived(ctx, orgID, id, a, version, true)
}

// RestoreWorkType restores a work type.
func (s *Service) RestoreWorkType(ctx context.Context, orgID, id string, a Actor, version int64) (WorkType, error) {
	return s.setWorkTypeArchived(ctx, orgID, id, a, version, false)
}

func (s *Service) setWorkTypeArchived(ctx context.Context, orgID, id string, a Actor, version int64, archive bool) (WorkType, error) {
	now := s.now()
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getWorkType(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := checkVersion(cur.Version, version); err != nil {
			return err
		}
		if cur.ArchivedAt.Valid == archive {
			return nil
		}
		params := dbq.SetWorkTypeArchivedAtParams{At: stamp(now), Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: id}
		action := audit.WorkTypeRestored
		if archive {
			params.ArchivedAt = nullStr(ptr(stamp(now)))
			action = audit.WorkTypeArchived
		}
		if err := q.SetWorkTypeArchivedAt(ctx, params); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, action, "work_type", id, nil)
	})
	if err != nil {
		return WorkType{}, err
	}
	return s.GetWorkType(ctx, orgID, id)
}
