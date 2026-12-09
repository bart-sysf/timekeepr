package catalog

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

// Customer is a customer as the API shows it.
type Customer struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Notes              string `json:"notes"`
	Archived           bool   `json:"archived"`
	ActiveProjectCount int64  `json:"active_project_count"`
	Version            int64  `json:"version"`
	CreatedAt          string `json:"created_at"`
	UpdatedAt          string `json:"updated_at"`
}

// CustomerInput creates a customer.
type CustomerInput struct{ Name, Notes string }

// CustomerPatch changes a customer; nil fields stay unchanged.
type CustomerPatch struct{ Name, Notes *string }

func customerFields(name, notes string) map[string]any {
	return map[string]any{"name": name, "notes": notes}
}

type customerRow struct {
	ID                 string
	Name               string
	Notes              string
	ArchivedAt         sql.NullString
	Version            int64
	CreatedAt          string
	UpdatedAt          string
	ActiveProjectCount int64
}

func toCustomer(r customerRow) Customer {
	return Customer{ID: r.ID, Name: r.Name, Notes: r.Notes, Archived: r.ArchivedAt.Valid, ActiveProjectCount: r.ActiveProjectCount,
		Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func getCustomer(ctx context.Context, q *dbq.Queries, orgID, id string) (customerRow, error) {
	r, err := q.GetCustomer(ctx, dbq.GetCustomerParams{OrganizationID: orgID, ID: id})
	if err != nil {
		return customerRow{}, notFound(err)
	}
	return customerRow(r), nil
}

// GetCustomer returns one customer of the organization.
func (s *Service) GetCustomer(ctx context.Context, orgID, id string) (Customer, error) {
	r, err := getCustomer(ctx, s.DB.Queries(), orgID, id)
	if err != nil {
		return Customer{}, err
	}
	return toCustomer(r), nil
}

// ListCustomers lists customers ordered by name.
func (s *Service) ListCustomers(ctx context.Context, orgID string, p ListParams) ([]Customer, *int, error) {
	rows, err := s.DB.Queries().ListCustomers(ctx, dbq.ListCustomersParams{OrganizationID: orgID, Status: p.status(),
		RowLimit: p.limit() + 1, RowOffset: int64(p.Offset)})
	if err != nil {
		return nil, nil, fmt.Errorf("catalog: list customers: %w", err)
	}
	items := make([]Customer, 0, len(rows))
	for _, r := range rows {
		items = append(items, toCustomer(customerRow(r)))
	}
	items, next := page(items, p)
	return items, next, nil
}

// CreateCustomer adds a customer.
func (s *Service) CreateCustomer(ctx context.Context, orgID string, a Actor, in CustomerInput) (Customer, error) {
	name, err := validateName(in.Name)
	if err != nil {
		return Customer{}, err
	}
	notes, err := cleanText("notes", in.Notes, 2000)
	if err != nil {
		return Customer{}, err
	}
	id, now := ids.New(), s.now()
	err = s.DB.Tx(ctx, func(q *dbq.Queries) error {
		if err := q.InsertCustomer(ctx, dbq.InsertCustomerParams{ID: id, OrganizationID: orgID, Name: name, NameKey: nameKey(name),
			Notes: notes, At: stamp(now), Actor: a.UserID, Source: a.Source}); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, audit.CustomerCreated, "customer", id, created(customerFields(name, notes)))
	})
	if err != nil {
		return Customer{}, err
	}
	return s.GetCustomer(ctx, orgID, id)
}

// UpdateCustomer changes the name or notes of an active customer.
func (s *Service) UpdateCustomer(ctx context.Context, orgID, id string, a Actor, version int64, p CustomerPatch) (Customer, error) {
	now := s.now()
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getCustomer(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := checkVersion(cur.Version, version); err != nil {
			return err
		}
		if cur.ArchivedAt.Valid {
			return ErrCustomerArchived
		}
		name, notes := cur.Name, cur.Notes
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
		changes := diff(customerFields(cur.Name, cur.Notes), customerFields(name, notes))
		if changes == nil {
			return nil
		}
		if err := q.UpdateCustomer(ctx, dbq.UpdateCustomerParams{Name: name, NameKey: nameKey(name), Notes: notes, At: stamp(now),
			Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: id}); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, audit.CustomerUpdated, "customer", id, changes)
	})
	if err != nil {
		return Customer{}, err
	}
	return s.GetCustomer(ctx, orgID, id)
}

// ArchiveCustomer archives a customer. With active projects it needs
// archiveProjects, which archives them in the same transaction.
func (s *Service) ArchiveCustomer(ctx context.Context, orgID, id string, a Actor, version int64, archiveProjects bool) (Customer, error) {
	now := s.now()
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getCustomer(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := checkVersion(cur.Version, version); err != nil {
			return err
		}
		if cur.ArchivedAt.Valid {
			return nil
		}
		projectIDs, err := q.ListActiveProjectIDsForCustomer(ctx, dbq.ListActiveProjectIDsForCustomerParams{OrganizationID: orgID, CustomerID: nullStr(&id)})
		if err != nil {
			return err
		}
		if len(projectIDs) > 0 && !archiveProjects {
			return ErrCustomerHasActiveProjects
		}
		at := nullStr(ptr(stamp(now)))
		if err := q.SetCustomerArchivedAt(ctx, dbq.SetCustomerArchivedAtParams{ArchivedAt: at, At: stamp(now), Actor: a.UserID, Source: a.Source,
			OrganizationID: orgID, ID: id}); err != nil {
			return err
		}
		if err := s.record(ctx, q, now, orgID, a, audit.CustomerArchived, "customer", id, nil); err != nil {
			return err
		}
		for _, pid := range projectIDs {
			if err := q.SetProjectArchivedAt(ctx, dbq.SetProjectArchivedAtParams{ArchivedAt: at, At: stamp(now), Actor: a.UserID, Source: a.Source,
				OrganizationID: orgID, ID: pid}); err != nil {
				return err
			}
			if err := s.record(ctx, q, now, orgID, a, audit.ProjectArchived, "project", pid, nil); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Customer{}, err
	}
	return s.GetCustomer(ctx, orgID, id)
}

// RestoreCustomer restores a customer. Its projects stay archived.
func (s *Service) RestoreCustomer(ctx context.Context, orgID, id string, a Actor, version int64) (Customer, error) {
	now := s.now()
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getCustomer(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := checkVersion(cur.Version, version); err != nil {
			return err
		}
		if !cur.ArchivedAt.Valid {
			return nil
		}
		if err := q.SetCustomerArchivedAt(ctx, dbq.SetCustomerArchivedAtParams{At: stamp(now), Actor: a.UserID, Source: a.Source,
			OrganizationID: orgID, ID: id}); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, audit.CustomerRestored, "customer", id, nil)
	})
	if err != nil {
		return Customer{}, err
	}
	return s.GetCustomer(ctx, orgID, id)
}

func ptr[T any](v T) *T { return &v }
