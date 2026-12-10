package entries

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/billability"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

const resourceMileage = "mileage_entry"

// MileageEntry is a mileage entry as the API shows it. DistanceMeters is the
// full distance driven.
type MileageEntry struct {
	Kind             string  `json:"kind"`
	ID               string  `json:"id"`
	User             UserRef `json:"user"`
	Project          Ref     `json:"project"`
	Customer         *Ref    `json:"customer"`
	WorkDate         string  `json:"work_date"`
	DistanceMeters   int64   `json:"distance_meters"`
	Origin           string  `json:"origin"`
	Destination      string  `json:"destination"`
	ReturnTrip       bool    `json:"return_trip"`
	Purpose          string  `json:"purpose"`
	BillableOverride *bool   `json:"billable_override"`
	IsBillable       bool    `json:"is_billable"`
	State            string  `json:"state"`
	ProcessedAt      *string `json:"processed_at"`
	Deleted          bool    `json:"deleted"`
	Source           string  `json:"source"`
	Version          int64   `json:"version"`
	CreatedAt        string  `json:"created_at"`
	UpdatedAt        string  `json:"updated_at"`
}

func (MileageEntry) entry() {}

// MileageFields is the body of a mileage PATCH.
type MileageFields struct {
	UserID           catalog.Opt[string] `json:"user_id"`
	ProjectID        catalog.Opt[string] `json:"project_id"`
	WorkDate         catalog.Opt[string] `json:"work_date"`
	DistanceMeters   catalog.Opt[int64]  `json:"distance_meters"`
	Origin           catalog.Opt[string] `json:"origin"`
	Destination      catalog.Opt[string] `json:"destination"`
	ReturnTrip       catalog.Opt[bool]   `json:"return_trip"`
	Purpose          catalog.Opt[string] `json:"purpose"`
	BillableOverride catalog.Opt[bool]   `json:"billable_override"`
}

// MileageCreate is the body of a mileage create. A route fills the fields the
// body omits; the entry keeps no reference to it.
type MileageCreate struct {
	MileageFields
	RouteID catalog.Opt[string] `json:"route_id"`
}

type mileageState struct {
	userID, projectID, workDate  string
	meters                       int64
	origin, destination, purpose string
	returnTrip                   bool
	override                     sql.NullInt64
	billable                     bool
}

func (m mileageState) fields() map[string]any {
	return map[string]any{"user_id": m.userID, "project_id": m.projectID, "work_date": m.workDate, "distance_meters": m.meters,
		"origin": m.origin, "destination": m.destination, "return_trip": m.returnTrip, "purpose": m.purpose,
		"billable_override": auditBool(m.override), "is_billable": m.billable}
}

func (m mileageState) searchKey() string {
	return strings.ToLower(m.purpose + "\n" + m.origin + "\n" + m.destination)
}

func mileageRow(r dbq.GetMileageEntryRow) dbq.ListEntriesRow {
	return dbq.ListEntriesRow{Kind: KindMileage, ID: r.ID, UserID: r.UserID, UserName: r.UserName, ProjectID: r.ProjectID, ProjectName: r.ProjectName,
		ProjectArchivedAt: r.ProjectArchivedAt, CustomerID: r.CustomerID, CustomerName: r.CustomerName, CustomerArchivedAt: r.CustomerArchivedAt,
		WorkDate: r.WorkDate, DistanceMeters: r.DistanceMeters, Origin: r.Origin, Destination: r.Destination, ReturnTrip: r.ReturnTrip,
		Purpose: r.Purpose, BillableOverride: r.BillableOverride, IsBillable: r.IsBillable, ProcessedAt: r.ProcessedAt,
		DeletedAt: r.DeletedAt, Version: r.Version, CreatedAt: r.CreatedAt, CreatedSource: r.CreatedSource, UpdatedAt: r.UpdatedAt}
}

func toMileage(r dbq.ListEntriesRow) MileageEntry {
	return MileageEntry{Kind: KindMileage, ID: r.ID, User: UserRef{ID: r.UserID, DisplayName: r.UserName},
		Project:  Ref{ID: r.ProjectID, Name: r.ProjectName, Archived: r.ProjectArchivedAt.Valid},
		Customer: customerRef(r.CustomerID, r.CustomerName, r.CustomerArchivedAt),
		WorkDate: r.WorkDate, DistanceMeters: r.DistanceMeters, Origin: r.Origin, Destination: r.Destination, ReturnTrip: r.ReturnTrip == 1,
		Purpose: r.Purpose, BillableOverride: boolPtr(r.BillableOverride), IsBillable: r.IsBillable == 1,
		State: state(r.IsBillable, r.ProcessedAt), ProcessedAt: strPtr(r.ProcessedAt), Deleted: r.DeletedAt.Valid,
		Source: r.CreatedSource, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}

func getMileage(ctx context.Context, q *dbq.Queries, orgID, id string) (dbq.GetMileageEntryRow, error) {
	r, err := q.GetMileageEntry(ctx, dbq.GetMileageEntryParams{OrganizationID: orgID, ID: id})
	return r, notFound(err)
}

func readMileage(ctx context.Context, q *dbq.Queries, orgID, id string) (MileageEntry, error) {
	r, err := getMileage(ctx, q, orgID, id)
	if err != nil {
		return MileageEntry{}, err
	}
	return toMileage(mileageRow(r)), nil
}

// GetMileage returns a mileage entry that is not deleted.
func (s *Service) GetMileage(ctx context.Context, orgID, id string, acc Access) (MileageEntry, error) {
	out, err := readMileage(ctx, s.DB.Queries(), orgID, id)
	if err == nil && (out.Deleted || !acc.allows(out.User.ID)) {
		return MileageEntry{}, ErrNotFound
	}
	return out, err
}

func checkMeters(n int64) error {
	if n < 1 || n > catalog.MaxDistanceMeters {
		return fieldErr("distance_meters", "range")
	}
	return nil
}

func resolveMileage(ctx context.Context, q *dbq.Queries, orgID, projectID string, entry *bool) (bool, error) {
	p, err := q.GetProject(ctx, dbq.GetProjectParams{OrganizationID: orgID, ID: projectID})
	if err != nil {
		return false, err
	}
	return billability.ResolveMileage(p.MileageBillableDefault == 1, entry), nil
}

// activeRoute returns the route a create names.
func activeRoute(ctx context.Context, q *dbq.Queries, orgID, id string) (dbq.GetRouteRow, error) {
	var route dbq.GetRouteRow
	err := available("route_id", id, func() (bool, error) {
		var err error
		route, err = q.GetRoute(ctx, dbq.GetRouteParams{OrganizationID: orgID, ID: id})
		return !route.ArchivedAt.Valid, err
	})
	return route, err
}

// newMileage validates a create body in the documented field order.
func newMileage(ctx context.Context, q *dbq.Queries, orgID string, a catalog.Actor, f MileageCreate) (mileageState, error) {
	var m mileageState
	var route *dbq.GetRouteRow
	if given(f.RouteID) {
		r, err := activeRoute(ctx, q, orgID, f.RouteID.Value)
		if err != nil {
			return m, err
		}
		route = &r
	}
	var err error
	m.userID = a.UserID
	if given(f.UserID) {
		m.userID = f.UserID.Value
	}
	if err = checkMember(ctx, q, orgID, m.userID); err != nil {
		return m, err
	}
	if !given(f.ProjectID) && route != nil && route.DefaultProjectID.Valid {
		m.projectID = route.DefaultProjectID.String
	} else if m.projectID, err = required("project_id", f.ProjectID); err != nil {
		return m, err
	}
	if err = checkProject(ctx, q, orgID, m.projectID); err != nil {
		return m, err
	}
	if m.workDate, err = required("work_date", f.WorkDate); err != nil {
		return m, err
	}
	if _, err = parseDate(m.workDate); err != nil {
		return m, err
	}
	m.returnTrip = f.ReturnTrip.Value
	switch {
	case given(f.DistanceMeters):
		m.meters = f.DistanceMeters.Value
	case route != nil:
		m.meters = route.DistanceMeters
		if m.returnTrip {
			m.meters *= 2
		}
	default:
		return m, fieldErr("distance_meters", "required")
	}
	if err = checkMeters(m.meters); err != nil {
		return m, err
	}
	// text takes the sent value, which wins, or else the route's.
	text := func(field string, sent catalog.Opt[string], fromRoute func() string, clean func(string) (string, error)) (string, error) {
		if !given(sent) && route != nil {
			return fromRoute(), nil
		}
		v, err := required(field, sent)
		if err != nil {
			return "", err
		}
		return clean(v)
	}
	if m.origin, err = text("origin", f.Origin, func() string { return route.Origin }, cleanOrigin); err != nil {
		return m, err
	}
	if m.destination, err = text("destination", f.Destination, func() string { return route.Destination }, cleanDestination); err != nil {
		return m, err
	}
	purpose, err := required("purpose", f.Purpose)
	if err != nil {
		return m, err
	}
	if m.purpose, err = cleanPurpose(purpose); err != nil {
		return m, err
	}
	entry := override(f.BillableOverride)
	m.override = nullBool(entry)
	m.billable, err = resolveMileage(ctx, q, orgID, m.projectID, entry)
	return m, err
}

func insertMileage(ctx context.Context, q *dbq.Queries, now time.Time, orgID string, a catalog.Actor, m mileageState) (MileageEntry, error) {
	id := ids.New()
	if err := q.InsertMileageEntry(ctx, dbq.InsertMileageEntryParams{ID: id, OrganizationID: orgID, UserID: m.userID, ProjectID: m.projectID,
		WorkDate: m.workDate, DistanceMeters: m.meters, Origin: m.origin, Destination: m.destination, ReturnTrip: boolInt(m.returnTrip),
		Purpose: m.purpose, SearchKey: m.searchKey(), BillableOverride: m.override, IsBillable: boolInt(m.billable),
		At: stamp(now), Actor: a.UserID, Source: a.Source}); err != nil {
		return MileageEntry{}, err
	}
	if err := record(ctx, q, now, orgID, a, audit.MileageEntryCreated, resourceMileage, id, catalog.Created(m.fields())); err != nil {
		return MileageEntry{}, err
	}
	return readMileage(ctx, q, orgID, id)
}

// CreateMileage registers mileage. With idem, a repeated request returns the
// stored response and the entry is zero.
func (s *Service) CreateMileage(ctx context.Context, orgID string, a catalog.Actor, f MileageCreate, idem *Idempotency) (MileageEntry, *Stored, error) {
	if err := ownUser(a, f.UserID); err != nil {
		return MileageEntry{}, nil, err // before a stored response can be replayed
	}
	now := s.now()
	return create(ctx, s, idem, now, func(q *dbq.Queries) (MileageEntry, error) {
		m, err := newMileage(ctx, q, orgID, a, f)
		if err != nil {
			return MileageEntry{}, err
		}
		return insertMileage(ctx, q, now, orgID, a, m)
	})
}

// UpdateMileage changes a mileage entry; fields that are not sent stay
// unchanged. The distance is never derived from the return-trip flag.
func (s *Service) UpdateMileage(ctx context.Context, orgID, id string, a catalog.Actor, version int64, f MileageFields) (MileageEntry, error) {
	now := s.now()
	var out MileageEntry
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getMileage(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if cur.DeletedAt.Valid {
			return ErrNotFound
		}
		if err := ownEntry(a, cur.UserID); err != nil {
			return err
		}
		if err := ownUser(a, f.UserID); err != nil {
			return err
		}
		if err := checkWrite(cur.Version, version, cur.ProcessedAt); err != nil {
			return err
		}
		before := mileageState{userID: cur.UserID, projectID: cur.ProjectID, workDate: cur.WorkDate, meters: cur.DistanceMeters,
			origin: cur.Origin, destination: cur.Destination, purpose: cur.Purpose, returnTrip: cur.ReturnTrip == 1,
			override: cur.BillableOverride, billable: cur.IsBillable == 1}
		m := before
		if m.userID, err = patchedRef("user_id", f.UserID, m.userID, func(v string) error { return checkMember(ctx, q, orgID, v) }); err != nil {
			return err
		}
		if m.projectID, err = patchedRef("project_id", f.ProjectID, m.projectID, func(v string) error { return checkProject(ctx, q, orgID, v) }); err != nil {
			return err
		}
		if m.workDate, err = patched("work_date", f.WorkDate, m.workDate); err != nil {
			return err
		}
		if _, err := parseDate(m.workDate); err != nil {
			return err
		}
		if m.meters, err = patched("distance_meters", f.DistanceMeters, m.meters); err != nil {
			return err
		}
		if err := checkMeters(m.meters); err != nil {
			return err
		}
		if m.origin, err = patchedText("origin", f.Origin, m.origin, cleanOrigin); err != nil {
			return err
		}
		if m.destination, err = patchedText("destination", f.Destination, m.destination, cleanDestination); err != nil {
			return err
		}
		if m.returnTrip, err = patched("return_trip", f.ReturnTrip, m.returnTrip); err != nil {
			return err
		}
		if m.purpose, err = patchedText("purpose", f.Purpose, m.purpose, cleanPurpose); err != nil {
			return err
		}
		reresolve := !m.override.Valid && m.projectID != before.projectID
		if f.BillableOverride.Set {
			m.override = nullBool(override(f.BillableOverride))
			reresolve = true
		}
		if reresolve {
			if m.billable, err = resolveMileage(ctx, q, orgID, m.projectID, boolPtr(m.override)); err != nil {
				return err
			}
		}
		if changes := catalog.Diff(before.fields(), m.fields()); changes != nil {
			if err := q.UpdateMileageEntry(ctx, dbq.UpdateMileageEntryParams{UserID: m.userID, ProjectID: m.projectID, WorkDate: m.workDate,
				DistanceMeters: m.meters, Origin: m.origin, Destination: m.destination, ReturnTrip: boolInt(m.returnTrip), Purpose: m.purpose,
				SearchKey: m.searchKey(), BillableOverride: m.override, IsBillable: boolInt(m.billable),
				At: stamp(now), Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: id}); err != nil {
				return err
			}
			if err := record(ctx, q, now, orgID, a, audit.MileageEntryUpdated, resourceMileage, id, changes); err != nil {
				return err
			}
		}
		out, err = readMileage(ctx, q, orgID, id)
		return err
	})
	if err != nil {
		return MileageEntry{}, err
	}
	return out, nil
}

// DeleteMileage soft-deletes a mileage entry.
func (s *Service) DeleteMileage(ctx context.Context, orgID, id string, a catalog.Actor, version int64) (MileageEntry, error) {
	return s.setMileageDeleted(ctx, orgID, id, a, version, true)
}

// RestoreMileage brings a deleted mileage entry back.
func (s *Service) RestoreMileage(ctx context.Context, orgID, id string, a catalog.Actor, version int64) (MileageEntry, error) {
	return s.setMileageDeleted(ctx, orgID, id, a, version, false)
}

func (s *Service) setMileageDeleted(ctx context.Context, orgID, id string, a catalog.Actor, version int64, deleted bool) (MileageEntry, error) {
	if a.TokenID != "" {
		return MileageEntry{}, ErrForbidden
	}
	now := s.now()
	var out MileageEntry
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getMileage(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := checkWrite(cur.Version, version, cur.ProcessedAt); err != nil {
			return err
		}
		if cur.DeletedAt.Valid != deleted {
			params := dbq.SetMileageEntryDeletedParams{At: stamp(now), Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: id}
			action := audit.MileageEntryRestored
			if deleted {
				params.DeletedAt, params.DeletedBy = nullStr(stamp(now)), nullStr(a.UserID)
				action = audit.MileageEntryDeleted
			}
			if err := q.SetMileageEntryDeleted(ctx, params); err != nil {
				return err
			}
			if err := record(ctx, q, now, orgID, a, action, resourceMileage, id, nil); err != nil {
				return err
			}
		}
		out, err = readMileage(ctx, q, orgID, id)
		return err
	})
	if err != nil {
		return MileageEntry{}, err
	}
	return out, nil
}
