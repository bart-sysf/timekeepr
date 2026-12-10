package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

type noInput struct{}

type organizationOut struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Slug     string `json:"slug"`
	Timezone string `json:"timezone"`
	Archived bool   `json:"archived"`
	Today    string `json:"today"`
}

type organizationsOut struct {
	Organizations []organizationOut `json:"organizations"`
}

// namedOut refers to a catalog record.
type namedOut struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type customersOut struct {
	Customers []namedOut `json:"customers"`
}

type listProjectsIn struct {
	CustomerID *string `json:"customer_id,omitempty" jsonschema:"ID from list_customers, or none for internal projects; omit for all projects"`
}

type projectOut struct {
	ID                     string    `json:"id"`
	Name                   string    `json:"name"`
	Customer               *namedOut `json:"customer"`
	TimeBillableDefault    bool      `json:"time_billable_default"`
	MileageBillableDefault bool      `json:"mileage_billable_default"`
}

type projectsOut struct {
	Projects []projectOut `json:"projects"`
}

type listWorkTypesIn struct {
	ProjectID *string `json:"project_id,omitempty" jsonschema:"ID from list_projects, to see each work type's billability on it"`
}

type workTypeOut struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	EffectiveBillable *bool  `json:"effective_billable,omitempty"`
}

type workTypesOut struct {
	WorkTypes []workTypeOut `json:"work_types"`
}

type routeOut struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Origin         string    `json:"origin"`
	Destination    string    `json:"destination"`
	DistanceMeters int64     `json:"distance_meters"`
	DefaultProject *namedOut `json:"default_project"`
}

type routesOut struct {
	Routes []routeOut `json:"routes"`
}

// all reads every page of an active catalog list, which the service orders by
// name.
func all[T any](list func(catalog.ListParams) ([]T, *int, error)) ([]T, error) {
	p := catalog.ListParams{Status: catalog.StatusActive, Limit: 500}
	out := []T{}
	for {
		items, next, err := list(p)
		if err != nil {
			return nil, err
		}
		out = append(out, items...)
		if next == nil {
			return out, nil
		}
		p.Offset = *next
	}
}

// mapped turns records into their tool shape; an empty list stays a list.
func mapped[T, U any](items []T, convert func(T) U) []U {
	out := make([]U, 0, len(items))
	for _, item := range items {
		out = append(out, convert(item))
	}
	return out
}

func (d Deps) addCatalogTools(s *mcp.Server) {
	addTool(d, s, "list_organizations", "The organization this token works in, with its timezone and today's date.", reads,
		func(_ context.Context, c call, _ noInput) (organizationsOut, error) {
			return organizationsOut{[]organizationOut{{ID: c.org.ID, Name: c.org.Name, Slug: c.org.Slug, Timezone: c.org.Timezone,
				Archived: c.org.Archived, Today: d.Entries.Today(c.org.Timezone)}}}, nil
		})
	addTool(d, s, "list_customers", "Active customers.", reads, d.listCustomers)
	addTool(d, s, "list_projects", "Active projects with their billability defaults, optionally for one customer (`none` for internal projects).", reads, d.listProjects)
	addTool(d, s, "list_work_types", "Active work types; with project_id, each one's effective time billability on that project.", reads, d.listWorkTypes)
	addTool(d, s, "list_routes", "Active frequent routes with one-way distances in meters.", reads, d.listRoutes)
}

func (d Deps) listCustomers(ctx context.Context, c call, _ noInput) (customersOut, error) {
	items, err := all(func(p catalog.ListParams) ([]catalog.Customer, *int, error) {
		return d.Catalog.ListCustomers(ctx, c.org.ID, p)
	})
	if err != nil {
		return customersOut{}, err
	}
	return customersOut{mapped(items, func(v catalog.Customer) namedOut { return namedOut{v.ID, v.Name} })}, nil
}

func (d Deps) listProjects(ctx context.Context, c call, in listProjectsIn) (projectsOut, error) {
	var customer string
	if in.CustomerID != nil {
		if customer = *in.CustomerID; customer != "none" && !ids.Valid(customer) {
			return projectsOut{}, &catalog.FieldError{Field: "customer_id", Code: "invalid"}
		}
	}
	items, err := all(func(p catalog.ListParams) ([]catalog.Project, *int, error) {
		return d.Catalog.ListProjects(ctx, c.org.ID, catalog.ProjectListParams{ListParams: p, Customer: customer})
	})
	if err != nil {
		return projectsOut{}, err
	}
	return projectsOut{mapped(items, func(v catalog.Project) projectOut {
		out := projectOut{ID: v.ID, Name: v.Name, TimeBillableDefault: v.TimeBillableDefault, MileageBillableDefault: v.MileageBillableDefault}
		if v.Customer != nil {
			out.Customer = &namedOut{v.Customer.ID, v.Customer.Name}
		}
		return out
	})}, nil
}

// billabilityOn is each work type's effective time billability on an active
// project.
func (d Deps) billabilityOn(ctx context.Context, orgID, projectID string) (map[string]bool, error) {
	project, err := d.Catalog.GetProject(ctx, orgID, projectID)
	if err != nil {
		return nil, err
	}
	if project.Archived {
		return nil, catalog.ErrNotFound
	}
	rules, err := d.Catalog.ListRules(ctx, orgID, projectID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, r := range rules.Items {
		out[r.WorkType.ID] = r.EffectiveBillable
	}
	return out, nil
}

func (d Deps) listWorkTypes(ctx context.Context, c call, in listWorkTypesIn) (workTypesOut, error) {
	var effective map[string]bool
	if in.ProjectID != nil {
		var err error
		if effective, err = d.billabilityOn(ctx, c.org.ID, *in.ProjectID); err != nil {
			return workTypesOut{}, err
		}
	}
	items, err := all(func(p catalog.ListParams) ([]catalog.WorkType, *int, error) {
		return d.Catalog.ListWorkTypes(ctx, c.org.ID, p)
	})
	if err != nil {
		return workTypesOut{}, err
	}
	return workTypesOut{mapped(items, func(v catalog.WorkType) workTypeOut {
		out := workTypeOut{ID: v.ID, Name: v.Name, Description: v.Description}
		if b, ok := effective[v.ID]; ok {
			out.EffectiveBillable = &b
		}
		return out
	})}, nil
}

func (d Deps) listRoutes(ctx context.Context, c call, _ noInput) (routesOut, error) {
	items, err := all(func(p catalog.ListParams) ([]catalog.Route, *int, error) {
		return d.Catalog.ListRoutes(ctx, c.org.ID, p)
	})
	if err != nil {
		return routesOut{}, err
	}
	return routesOut{mapped(items, func(v catalog.Route) routeOut {
		out := routeOut{ID: v.ID, Name: v.Name, Origin: v.Origin, Destination: v.Destination, DistanceMeters: v.DistanceMeters}
		// An archived project cannot be registered on.
		if p := v.DefaultProject; p != nil && !p.Archived {
			out.DefaultProject = &namedOut{p.ID, p.Name}
		}
		return out
	})}, nil
}
