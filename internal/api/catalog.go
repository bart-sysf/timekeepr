package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/ids"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

// catalogError maps a catalog service error to its response.
func (h *handlers) catalogError(w http.ResponseWriter, r *http.Request, err error) {
	var fe *catalog.FieldError
	switch {
	case errors.Is(err, catalog.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "Not found.", nil)
	case errors.Is(err, catalog.ErrNameTaken):
		WriteError(w, http.StatusConflict, "name_taken", "Another active record already uses this name.", []FieldError{{Field: "name", Code: "taken"}})
	case errors.Is(err, catalog.ErrVersionConflict):
		WriteError(w, http.StatusConflict, "version_conflict", "This record was changed by someone else.", nil)
	case errors.Is(err, catalog.ErrCustomerHasActiveProjects):
		WriteError(w, http.StatusConflict, "customer_has_active_projects", "Archive the customer's active projects first, or archive them together.", nil)
	case errors.Is(err, catalog.ErrCustomerArchived):
		WriteError(w, http.StatusConflict, "customer_archived", "Restore the customer first.", nil)
	case errors.Is(err, catalog.ErrProjectArchived):
		WriteError(w, http.StatusConflict, "project_archived", "This project is archived.", nil)
	case errors.Is(err, catalog.ErrWorkTypeArchived):
		WriteError(w, http.StatusConflict, "work_type_archived", "This work type is archived.", nil)
	case errors.Is(err, catalog.ErrRouteArchived):
		WriteError(w, http.StatusConflict, "route_archived", "This route is archived.", nil)
	case errors.Is(err, catalog.ErrProjectHasEntries):
		WriteError(w, http.StatusConflict, "project_has_entries", "This project has entries. Create a new project instead.", nil)
	case errors.As(err, &fe):
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", msgValidation, []FieldError{{Field: fe.Field, Code: fe.Code}})
	default:
		h.internalError(w, r, err)
	}
}

// writable returns the organization and actor of a write request, or answers
// 409 organization_archived.
func (h *handlers) writable(w http.ResponseWriter, r *http.Request) (organization.Org, catalog.Actor, bool) {
	org := organization.FromContext(r.Context())
	if !organization.RequireWritable(w, org) {
		return org, catalog.Actor{}, false
	}
	p := principal(r)
	return org, catalog.Actor{UserID: p.UserID, Source: p.Source(), TokenID: p.TokenID, ReadAll: p.Preset == tokens.PresetReports}, true
}

// needVersion answers 422 version/required when the body carried no version.
func needVersion(w http.ResponseWriter, v *int64) (int64, bool) {
	if v == nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", msgValidation, []FieldError{{Field: "version", Code: "required"}})
		return 0, false
	}
	return *v, true
}

func badQuery(w http.ResponseWriter) {
	WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid query parameter.", nil)
}

// listParams parses status, limit and offset. It answers 400 on a malformed value.
func listParams(w http.ResponseWriter, r *http.Request) (catalog.ListParams, bool) {
	q := r.URL.Query()
	p := catalog.ListParams{Status: catalog.StatusActive, Limit: 500}
	if v := q.Get("status"); q.Has("status") {
		if v != catalog.StatusActive && v != catalog.StatusArchived && v != catalog.StatusAll {
			badQuery(w)
			return p, false
		}
		p.Status = v
	}
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n < 1 || n > 500 {
			badQuery(w)
			return p, false
		}
		p.Limit = n
	}
	if q.Has("offset") {
		n, err := strconv.Atoi(q.Get("offset"))
		if err != nil || n < 0 {
			badQuery(w)
			return p, false
		}
		p.Offset = n
	}
	return p, true
}

type listBody[T any] struct {
	Items      []T  `json:"items"`
	NextOffset *int `json:"next_offset"`
}

type versionBody struct {
	Version *int64 `json:"version"`
}

// Organization.

func (h *handlers) patchOrganization(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Version  *int64  `json:"version"`
		Timezone *string `json:"timezone"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	version, ok := needVersion(w, in.Version)
	if !ok {
		return
	}
	out, err := h.Catalog.UpdateOrganizationTimezone(r.Context(), org.ID, actor, version, in.Timezone)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// Customers.

func (h *handlers) listCustomers(w http.ResponseWriter, r *http.Request) {
	p, ok := listParams(w, r)
	if !ok {
		return
	}
	items, next, err := h.Catalog.ListCustomers(r.Context(), organization.FromContext(r.Context()).ID, p)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, listBody[catalog.Customer]{items, next})
}

func (h *handlers) createCustomer(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Name  string `json:"name"`
		Notes string `json:"notes"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := h.Catalog.CreateCustomer(r.Context(), org.ID, actor, catalog.CustomerInput{Name: in.Name, Notes: in.Notes})
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *handlers) getCustomer(w http.ResponseWriter, r *http.Request) {
	out, err := h.Catalog.GetCustomer(r.Context(), organization.FromContext(r.Context()).ID, chi.URLParam(r, "id"))
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) patchCustomer(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Version *int64  `json:"version"`
		Name    *string `json:"name"`
		Notes   *string `json:"notes"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	version, ok := needVersion(w, in.Version)
	if !ok {
		return
	}
	out, err := h.Catalog.UpdateCustomer(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version, catalog.CustomerPatch{Name: in.Name, Notes: in.Notes})
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) archiveCustomer(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Version         *int64 `json:"version"`
		ArchiveProjects bool   `json:"archive_projects"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	version, ok := needVersion(w, in.Version)
	if !ok {
		return
	}
	out, err := h.Catalog.ArchiveCustomer(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version, in.ArchiveProjects)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) restoreCustomer(w http.ResponseWriter, r *http.Request) {
	org, actor, version, ok := h.versionWrite(w, r)
	if !ok {
		return
	}
	out, err := h.Catalog.RestoreCustomer(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// versionWrite handles the writable check and a body of only {"version"}.
func (h *handlers) versionWrite(w http.ResponseWriter, r *http.Request) (organization.Org, catalog.Actor, int64, bool) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return org, actor, 0, false
	}
	var in versionBody
	if !decodeJSON(w, r, &in) {
		return org, actor, 0, false
	}
	version, ok := needVersion(w, in.Version)
	return org, actor, version, ok
}

// Projects.

func (h *handlers) listProjects(w http.ResponseWriter, r *http.Request) {
	p, ok := listParams(w, r)
	if !ok {
		return
	}
	pp := catalog.ProjectListParams{ListParams: p}
	if r.URL.Query().Has("customer_id") {
		v := r.URL.Query().Get("customer_id")
		if v != "none" && !ids.Valid(v) {
			badQuery(w)
			return
		}
		pp.Customer = v
	}
	items, next, err := h.Catalog.ListProjects(r.Context(), organization.FromContext(r.Context()).ID, pp)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, listBody[catalog.Project]{items, next})
}

func (h *handlers) createProject(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Name                   string  `json:"name"`
		Notes                  string  `json:"notes"`
		CustomerID             *string `json:"customer_id"`
		TimeBillableDefault    *bool   `json:"time_billable_default"`
		MileageBillableDefault *bool   `json:"mileage_billable_default"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := h.Catalog.CreateProject(r.Context(), org.ID, actor, catalog.ProjectInput{Name: in.Name, Notes: in.Notes, CustomerID: in.CustomerID,
		TimeBillableDefault: in.TimeBillableDefault, MileageBillableDefault: in.MileageBillableDefault})
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *handlers) getProject(w http.ResponseWriter, r *http.Request) {
	out, err := h.Catalog.GetProject(r.Context(), organization.FromContext(r.Context()).ID, chi.URLParam(r, "id"))
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) patchProject(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Version                *int64              `json:"version"`
		Name                   *string             `json:"name"`
		Notes                  *string             `json:"notes"`
		CustomerID             catalog.Opt[string] `json:"customer_id"`
		TimeBillableDefault    *bool               `json:"time_billable_default"`
		MileageBillableDefault *bool               `json:"mileage_billable_default"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	version, ok := needVersion(w, in.Version)
	if !ok {
		return
	}
	out, err := h.Catalog.UpdateProject(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version, catalog.ProjectPatch{Name: in.Name, Notes: in.Notes,
		CustomerID: in.CustomerID, TimeBillableDefault: in.TimeBillableDefault, MileageBillableDefault: in.MileageBillableDefault})
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) archiveProject(w http.ResponseWriter, r *http.Request) {
	org, actor, version, ok := h.versionWrite(w, r)
	if !ok {
		return
	}
	out, err := h.Catalog.ArchiveProject(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) restoreProject(w http.ResponseWriter, r *http.Request) {
	org, actor, version, ok := h.versionWrite(w, r)
	if !ok {
		return
	}
	out, err := h.Catalog.RestoreProject(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) listRules(w http.ResponseWriter, r *http.Request) {
	out, err := h.Catalog.ListRules(r.Context(), organization.FromContext(r.Context()).ID, chi.URLParam(r, "id"))
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) putRule(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Version  *int64            `json:"version"`
		Billable catalog.Opt[bool] `json:"billable"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	version, ok := needVersion(w, in.Version)
	if !ok {
		return
	}
	out, err := h.Catalog.SetRule(r.Context(), org.ID, chi.URLParam(r, "id"), chi.URLParam(r, "workTypeId"), actor, version, in.Billable)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// Work types.

func (h *handlers) listWorkTypes(w http.ResponseWriter, r *http.Request) {
	p, ok := listParams(w, r)
	if !ok {
		return
	}
	items, next, err := h.Catalog.ListWorkTypes(r.Context(), organization.FromContext(r.Context()).ID, p)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, listBody[catalog.WorkType]{items, next})
}

func (h *handlers) createWorkType(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := h.Catalog.CreateWorkType(r.Context(), org.ID, actor, catalog.WorkTypeInput{Name: in.Name, Description: in.Description})
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *handlers) getWorkType(w http.ResponseWriter, r *http.Request) {
	out, err := h.Catalog.GetWorkType(r.Context(), organization.FromContext(r.Context()).ID, chi.URLParam(r, "id"))
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) patchWorkType(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Version     *int64  `json:"version"`
		Name        *string `json:"name"`
		Description *string `json:"description"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	version, ok := needVersion(w, in.Version)
	if !ok {
		return
	}
	out, err := h.Catalog.UpdateWorkType(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version, catalog.WorkTypePatch{Name: in.Name, Description: in.Description})
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) archiveWorkType(w http.ResponseWriter, r *http.Request) {
	org, actor, version, ok := h.versionWrite(w, r)
	if !ok {
		return
	}
	out, err := h.Catalog.ArchiveWorkType(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) restoreWorkType(w http.ResponseWriter, r *http.Request) {
	org, actor, version, ok := h.versionWrite(w, r)
	if !ok {
		return
	}
	out, err := h.Catalog.RestoreWorkType(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// Routes.

func (h *handlers) listRoutes(w http.ResponseWriter, r *http.Request) {
	p, ok := listParams(w, r)
	if !ok {
		return
	}
	items, next, err := h.Catalog.ListRoutes(r.Context(), organization.FromContext(r.Context()).ID, p)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, listBody[catalog.Route]{items, next})
}

func (h *handlers) createRoute(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Name             string  `json:"name"`
		Origin           string  `json:"origin"`
		Destination      string  `json:"destination"`
		DistanceMeters   *int64  `json:"distance_meters"`
		DefaultProjectID *string `json:"default_project_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := h.Catalog.CreateRoute(r.Context(), org.ID, actor, catalog.RouteInput{Name: in.Name, Origin: in.Origin, Destination: in.Destination,
		DistanceMeters: in.DistanceMeters, DefaultProjectID: in.DefaultProjectID})
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *handlers) getRoute(w http.ResponseWriter, r *http.Request) {
	out, err := h.Catalog.GetRoute(r.Context(), organization.FromContext(r.Context()).ID, chi.URLParam(r, "id"))
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) patchRoute(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Version          *int64              `json:"version"`
		Name             *string             `json:"name"`
		Origin           *string             `json:"origin"`
		Destination      *string             `json:"destination"`
		DistanceMeters   *int64              `json:"distance_meters"`
		DefaultProjectID catalog.Opt[string] `json:"default_project_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	version, ok := needVersion(w, in.Version)
	if !ok {
		return
	}
	out, err := h.Catalog.UpdateRoute(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version, catalog.RoutePatch{Name: in.Name, Origin: in.Origin,
		Destination: in.Destination, DistanceMeters: in.DistanceMeters, DefaultProjectID: in.DefaultProjectID})
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) archiveRoute(w http.ResponseWriter, r *http.Request) {
	org, actor, version, ok := h.versionWrite(w, r)
	if !ok {
		return
	}
	out, err := h.Catalog.ArchiveRoute(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) restoreRoute(w http.ResponseWriter, r *http.Request) {
	org, actor, version, ok := h.versionWrite(w, r)
	if !ok {
		return
	}
	out, err := h.Catalog.RestoreRoute(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.catalogError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
