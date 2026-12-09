package catalog

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

// MaxDistanceMeters is the longest one-way distance a route may have.
const MaxDistanceMeters = 2_000_000

// ProjectRef is the project summary shown inside a route.
type ProjectRef struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

// Route is a frequent route as the API shows it.
type Route struct {
	ID             string      `json:"id"`
	Name           string      `json:"name"`
	Origin         string      `json:"origin"`
	Destination    string      `json:"destination"`
	DistanceMeters int64       `json:"distance_meters"`
	DefaultProject *ProjectRef `json:"default_project"`
	Archived       bool        `json:"archived"`
	Version        int64       `json:"version"`
	CreatedAt      string      `json:"created_at"`
	UpdatedAt      string      `json:"updated_at"`
}

// RouteInput creates a route.
type RouteInput struct {
	Name, Origin, Destination string
	DistanceMeters            *int64
	DefaultProjectID          *string
}

// RoutePatch changes a route; unset fields stay unchanged.
type RoutePatch struct {
	Name, Origin, Destination *string
	DistanceMeters            *int64
	DefaultProjectID          Opt[string]
}

func routeFields(name, origin, dest string, meters int64, project sql.NullString) map[string]any {
	return map[string]any{"name": name, "origin": origin, "destination": dest, "distance_meters": meters, "default_project_id": refAny(project)}
}

type routeRow struct {
	ID                string
	Name              string
	Origin            string
	Destination       string
	DistanceMeters    int64
	DefaultProjectID  sql.NullString
	ArchivedAt        sql.NullString
	Version           int64
	CreatedAt         string
	UpdatedAt         string
	ProjectName       sql.NullString
	ProjectArchivedAt sql.NullString
}

func toRoute(r routeRow) Route {
	out := Route{ID: r.ID, Name: r.Name, Origin: r.Origin, Destination: r.Destination, DistanceMeters: r.DistanceMeters,
		Archived: r.ArchivedAt.Valid, Version: r.Version, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if r.DefaultProjectID.Valid {
		out.DefaultProject = &ProjectRef{ID: r.DefaultProjectID.String, Name: r.ProjectName.String, Archived: r.ProjectArchivedAt.Valid}
	}
	return out
}

func getRoute(ctx context.Context, q *dbq.Queries, orgID, id string) (routeRow, error) {
	r, err := q.GetRoute(ctx, dbq.GetRouteParams{OrganizationID: orgID, ID: id})
	if err != nil {
		return routeRow{}, notFound(err)
	}
	return routeRow(r), nil
}

func usableProject(ctx context.Context, q *dbq.Queries, orgID, id string) error {
	if !ids.Valid(id) {
		return fieldErr("default_project_id", "unavailable")
	}
	p, err := q.GetProject(ctx, dbq.GetProjectParams{OrganizationID: orgID, ID: id})
	if err == sql.ErrNoRows || (err == nil && p.ArchivedAt.Valid) {
		return fieldErr("default_project_id", "unavailable")
	}
	return err
}

func checkDistance(m int64) error {
	if m < 1 || m > MaxDistanceMeters {
		return fieldErr("distance_meters", "invalid")
	}
	return nil
}

// GetRoute returns one route of the organization.
func (s *Service) GetRoute(ctx context.Context, orgID, id string) (Route, error) {
	r, err := getRoute(ctx, s.DB.Queries(), orgID, id)
	if err != nil {
		return Route{}, err
	}
	return toRoute(r), nil
}

// ListRoutes lists routes ordered by name.
func (s *Service) ListRoutes(ctx context.Context, orgID string, p ListParams) ([]Route, *int, error) {
	rows, err := s.DB.Queries().ListRoutes(ctx, dbq.ListRoutesParams{OrganizationID: orgID, Status: p.status(),
		RowLimit: p.limit() + 1, RowOffset: int64(p.Offset)})
	if err != nil {
		return nil, nil, fmt.Errorf("catalog: list routes: %w", err)
	}
	items := make([]Route, 0, len(rows))
	for _, r := range rows {
		items = append(items, toRoute(routeRow(r)))
	}
	items, next := page(items, p)
	return items, next, nil
}

// CreateRoute adds a route.
func (s *Service) CreateRoute(ctx context.Context, orgID string, a Actor, in RouteInput) (Route, error) {
	name, err := validateName(in.Name)
	if err != nil {
		return Route{}, err
	}
	origin, err := cleanLine("origin", in.Origin, 200)
	if err != nil {
		return Route{}, err
	}
	dest, err := cleanLine("destination", in.Destination, 200)
	if err != nil {
		return Route{}, err
	}
	if in.DistanceMeters == nil {
		return Route{}, fieldErr("distance_meters", "required")
	}
	if err := checkDistance(*in.DistanceMeters); err != nil {
		return Route{}, err
	}
	id, now := ids.New(), s.now()
	err = s.DB.Tx(ctx, func(q *dbq.Queries) error {
		if in.DefaultProjectID != nil {
			if err := usableProject(ctx, q, orgID, *in.DefaultProjectID); err != nil {
				return err
			}
		}
		proj := nullStr(in.DefaultProjectID)
		if err := q.InsertRoute(ctx, dbq.InsertRouteParams{ID: id, OrganizationID: orgID, Name: name, NameKey: nameKey(name), Origin: origin,
			Destination: dest, DistanceMeters: *in.DistanceMeters, DefaultProjectID: proj, At: stamp(now), Actor: a.UserID, Source: a.Source}); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, audit.RouteCreated, "route", id, created(routeFields(name, origin, dest, *in.DistanceMeters, proj)))
	})
	if err != nil {
		return Route{}, err
	}
	return s.GetRoute(ctx, orgID, id)
}

// UpdateRoute changes an active route.
func (s *Service) UpdateRoute(ctx context.Context, orgID, id string, a Actor, version int64, p RoutePatch) (Route, error) {
	now := s.now()
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getRoute(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := checkVersion(cur.Version, version); err != nil {
			return err
		}
		if cur.ArchivedAt.Valid {
			return ErrRouteArchived
		}
		name, origin, dest, meters, proj := cur.Name, cur.Origin, cur.Destination, cur.DistanceMeters, cur.DefaultProjectID
		if p.Name != nil {
			if name, err = validateName(*p.Name); err != nil {
				return err
			}
		}
		if p.Origin != nil {
			if origin, err = cleanLine("origin", *p.Origin, 200); err != nil {
				return err
			}
		}
		if p.Destination != nil {
			if dest, err = cleanLine("destination", *p.Destination, 200); err != nil {
				return err
			}
		}
		if p.DistanceMeters != nil {
			if err := checkDistance(*p.DistanceMeters); err != nil {
				return err
			}
			meters = *p.DistanceMeters
		}
		if p.DefaultProjectID.Set {
			switch {
			case p.DefaultProjectID.Null:
				proj = sql.NullString{}
			case cur.DefaultProjectID.Valid && cur.DefaultProjectID.String == p.DefaultProjectID.Value:
				// Unchanged: accepted even when that project is archived now.
			default:
				if err := usableProject(ctx, q, orgID, p.DefaultProjectID.Value); err != nil {
					return err
				}
				proj = nullStr(&p.DefaultProjectID.Value)
			}
		}
		changes := diff(routeFields(cur.Name, cur.Origin, cur.Destination, cur.DistanceMeters, cur.DefaultProjectID), routeFields(name, origin, dest, meters, proj))
		if changes == nil {
			return nil
		}
		if err := q.UpdateRoute(ctx, dbq.UpdateRouteParams{Name: name, NameKey: nameKey(name), Origin: origin, Destination: dest,
			DistanceMeters: meters, DefaultProjectID: proj, At: stamp(now), Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: id}); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, audit.RouteUpdated, "route", id, changes)
	})
	if err != nil {
		return Route{}, err
	}
	return s.GetRoute(ctx, orgID, id)
}

// ArchiveRoute archives a route.
func (s *Service) ArchiveRoute(ctx context.Context, orgID, id string, a Actor, version int64) (Route, error) {
	return s.setRouteArchived(ctx, orgID, id, a, version, true)
}

// RestoreRoute restores a route.
func (s *Service) RestoreRoute(ctx context.Context, orgID, id string, a Actor, version int64) (Route, error) {
	return s.setRouteArchived(ctx, orgID, id, a, version, false)
}

func (s *Service) setRouteArchived(ctx context.Context, orgID, id string, a Actor, version int64, archive bool) (Route, error) {
	now := s.now()
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		cur, err := getRoute(ctx, q, orgID, id)
		if err != nil {
			return err
		}
		if err := checkVersion(cur.Version, version); err != nil {
			return err
		}
		if cur.ArchivedAt.Valid == archive {
			return nil
		}
		params := dbq.SetRouteArchivedAtParams{At: stamp(now), Actor: a.UserID, Source: a.Source, OrganizationID: orgID, ID: id}
		action := audit.RouteRestored
		if archive {
			params.ArchivedAt = nullStr(ptr(stamp(now)))
			action = audit.RouteArchived
		}
		if err := q.SetRouteArchivedAt(ctx, params); err != nil {
			return mapWrite(err)
		}
		return s.record(ctx, q, now, orgID, a, action, "route", id, nil)
	})
	if err != nil {
		return Route{}, err
	}
	return s.GetRoute(ctx, orgID, id)
}
