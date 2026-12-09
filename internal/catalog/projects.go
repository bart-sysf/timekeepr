package catalog

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

// CustomerRef is the customer summary shown inside a project.
type CustomerRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

// Project is a project as the API shows it.
type Project struct {
	ID                     string       `json:"id"`
	Name                   string       `json:"name"`
	Notes                  string       `json:"notes"`
	Customer               *CustomerRef `json:"customer"`
	TimeBillableDefault    bool         `json:"time_billable_default"`
	MileageBillableDefault bool         `json:"mileage_billable_default"`
	Archived               bool         `json:"archived"`
	Version                int64        `json:"version"`
	CreatedAt              string       `json:"created_at"`
	UpdatedAt              string       `json:"updated_at"`
}

// ProjectInput creates a project. Omitted defaults are true with a customer
// and false for an internal project.
type ProjectInput struct {
	Name                   string
	Notes                  string
	CustomerID             *string
	TimeBillableDefault    *bool
	MileageBillableDefault *bool
}

// ProjectPatch changes a project; unset fields stay unchanged.
type ProjectPatch struct {
	Name                   *string
	Notes                  *string
	CustomerID             Opt[string]
	TimeBillableDefault    *bool
	MileageBillableDefault *bool
}

// ProjectListParams add the customer filter: "" for any, "none" for internal
// projects, or a customer ID.
type ProjectListParams struct {
	ListParams
	Customer string
}

func projectFields(name, notes string, customerID sql.NullString, timeDef, mileDef bool) map[string]any {
	return map[string]any{"name": name, "notes": notes, "customer_id": refAny(customerID),
		"time_billable_default": timeDef, "mileage_billable_default": mileDef}
}

type projectRow struct {
	ID                     string
	CustomerID             sql.NullString
	Name                   string
	Notes                  string
	TimeBillableDefault    int64
	MileageBillableDefault int64
	ArchivedAt             sql.NullString
	Version                int64
	CreatedAt              string
	UpdatedAt              string
	CustomerName           sql.NullString
	CustomerArchivedAt     sql.NullString
}

func toProject(r projectRow) Project {
	p := Project{ID: r.ID, Name: r.Name, Notes: r.Notes, TimeBillableDefault: r.TimeBillableDefault == 1,
		MileageBillableDefault: r.MileageBillableDefault == 1, Archived: r.ArchivedAt.Valid, Version: r.Version,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if r.CustomerID.Valid {
		p.Customer = &CustomerRef{ID: r.CustomerID.String, Name: r.CustomerName.String, Archived: r.CustomerArchivedAt.Valid}
	}
	return p
}

func getProject(ctx context.Context, q *dbq.Queries, orgID, id string) (projectRow, error) {
	r, err := q.GetProject(ctx, dbq.GetProjectParams{OrganizationID: orgID, ID: id})
	if err != nil {
		return projectRow{}, notFound(err)
	}
	return projectRow(r), nil
}

// usableCustomer checks that a body reference names an active customer of the
// organization.
func usableCustomer(ctx context.Context, q *dbq.Queries, orgID, id string) error {
	if !ids.Valid(id) {
		return fieldErr("customer_id", "unavailable")
	}
	c, err := q.GetCustomer(ctx, dbq.GetCustomerParams{OrganizationID: orgID, ID: id})
	if err == sql.ErrNoRows || (err == nil && c.ArchivedAt.Valid) {
		return fieldErr("customer_id", "unavailable")
	}
	return err
}

// GetProject returns one project of the organization.
func (s *Service) GetProject(ctx context.Context, orgID, id string) (Project, error) {
	r, err := getProject(ctx, s.DB.Queries(), orgID, id)
	if err != nil {
		return Project{}, err
	}
	return toProject(r), nil
}

// ListProjects lists projects ordered by name.
func (s *Service) ListProjects(ctx context.Context, orgID string, p ProjectListParams) ([]Project, *int, error) {
	rows, err := s.DB.Queries().ListProjects(ctx, dbq.ListProjectsParams{OrganizationID: orgID, Status: p.status(), CustomerFilter: p.Customer,
		RowLimit: p.limit() + 1, RowOffset: int64(p.Offset)})
	if err != nil {
		return nil, nil, fmt.Errorf("catalog: list projects: %w", err)
	}
	items := make([]Project, 0, len(rows))
	for _, r := range rows {
		items = append(items, toProject(projectRow(r)))
	}
	items, next := page(items, p.ListParams)
	return items, next, nil
}

// CreateProject adds a project.
func (s *Service) CreateProject(ctx context.Context, orgID string, a Actor, in ProjectInput) (Project, error) {
	name, err := validateName(in.Name)
	if err != nil {
		return Project{}, err
	}
	notes, err := cleanText("notes", in.Notes, 2000)
	if err != nil {
		return Project{}, err
	}
	timeDef, mileDef := in.CustomerID != nil, in.CustomerID != nil
	if in.TimeBillableDefault != nil {
		timeDef = *in.TimeBillableDefault
	}
	if in.MileageBillableDefault != nil {
		mileDef = *in.MileageBillableDefault
	}
	id, now := ids.New(), s.now()
	err = s.DB.Tx(ctx, func(q *dbq.Queries) error {
		if in.CustomerID != nil {
			if err := usableCustomer(ctx, q, orgID, *in.CustomerID); err != nil {
				return err
			}
		}
		cust := nullStr(in.CustomerID)
		if err := q.InsertProject(ctx, dbq.InsertProjectParams{ID: id, OrganizationID: orgID, CustomerID: cust, Name: name, NameKey: nameKey(name),
			Notes: notes, TimeBillableDefault: boolInt(timeDef), MileageBillableDefault: boolInt(mileDef),
			At: stamp(now), Actor: a.UserID, Source: a.Source}); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, audit.ProjectCreated, "project", id, Created(projectFields(name, notes, cust, timeDef, mileDef)))
	})
	if err != nil {
		return Project{}, err
	}
	return s.GetProject(ctx, orgID, id)
}

func changesCustomer(cur sql.NullString, sent Opt[string]) bool {
	switch {
	case !sent.Set:
		return false
	case sent.Null:
		return cur.Valid
	}
	return !cur.Valid || cur.String != sent.Value
}

// UpdateProject changes an active project.
func (s *Service) UpdateProject(ctx context.Context, orgID, id string, a Actor, version int64, p ProjectPatch) (Project, error) {
	now := s.now()
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getProject(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := CheckVersion(cur.Version, version); err != nil {
			return err
		}
		if cur.ArchivedAt.Valid {
			return ErrProjectArchived
		}
		// A project with entries keeps its customer, so past work is never moved
		// to another customer. Deleted entries count too: they can be restored.
		if changesCustomer(cur.CustomerID, p.CustomerID) {
			n, err := q.CountProjectEntries(ctx, dbq.CountProjectEntriesParams{OrganizationID: orgID, ProjectID: id})
			if err != nil {
				return err
			}
			if n > 0 {
				return ErrProjectHasEntries
			}
		}
		name, notes, cust := cur.Name, cur.Notes, cur.CustomerID
		timeDef, mileDef := cur.TimeBillableDefault == 1, cur.MileageBillableDefault == 1
		if p.Name != nil {
			if name, err = validateName(*p.Name); err != nil {
				return err
			}
		}
		if p.Notes != nil {
			if notes, err = cleanText("notes", *p.Notes, 2000); err != nil {
				return err
			}
		}
		if p.CustomerID.Set {
			if p.CustomerID.Null {
				cust = sql.NullString{}
			} else {
				if err := usableCustomer(ctx, q, orgID, p.CustomerID.Value); err != nil {
					return err
				}
				cust = nullStr(&p.CustomerID.Value)
			}
		}
		if p.TimeBillableDefault != nil {
			timeDef = *p.TimeBillableDefault
		}
		if p.MileageBillableDefault != nil {
			mileDef = *p.MileageBillableDefault
		}
		changes := Diff(projectFields(cur.Name, cur.Notes, cur.CustomerID, cur.TimeBillableDefault == 1, cur.MileageBillableDefault == 1),
			projectFields(name, notes, cust, timeDef, mileDef))
		if changes == nil {
			return nil
		}
		if err := q.UpdateProject(ctx, dbq.UpdateProjectParams{CustomerID: cust, Name: name, NameKey: nameKey(name), Notes: notes,
			TimeBillableDefault: boolInt(timeDef), MileageBillableDefault: boolInt(mileDef), At: stamp(now), Actor: a.UserID, Source: a.Source,
			OrganizationID: orgID, ID: id}); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, audit.ProjectUpdated, "project", id, changes)
	})
	if err != nil {
		return Project{}, err
	}
	return s.GetProject(ctx, orgID, id)
}

// ArchiveProject archives a project.
func (s *Service) ArchiveProject(ctx context.Context, orgID, id string, a Actor, version int64) (Project, error) {
	return s.setProjectArchived(ctx, orgID, id, a, version, true)
}

// RestoreProject restores a project whose customer is active (or none).
func (s *Service) RestoreProject(ctx context.Context, orgID, id string, a Actor, version int64) (Project, error) {
	return s.setProjectArchived(ctx, orgID, id, a, version, false)
}

func (s *Service) setProjectArchived(ctx context.Context, orgID, id string, a Actor, version int64, archive bool) (Project, error) {
	now := s.now()
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getProject(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := CheckVersion(cur.Version, version); err != nil {
			return err
		}
		if cur.ArchivedAt.Valid == archive {
			return nil
		}
		params := dbq.SetProjectArchivedAtParams{At: stamp(now), Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: id}
		action := audit.ProjectRestored
		if archive {
			params.ArchivedAt = nullStr(ptr(stamp(now)))
			action = audit.ProjectArchived
		} else if cur.CustomerArchivedAt.Valid {
			return ErrCustomerArchived
		}
		if err := q.SetProjectArchivedAt(ctx, params); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, action, "project", id, nil)
	})
	if err != nil {
		return Project{}, err
	}
	return s.GetProject(ctx, orgID, id)
}
