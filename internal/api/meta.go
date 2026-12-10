// Package api serves the JSON REST API under /api/v1.
package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/netip"

	"github.com/go-chi/chi/v5"

	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/organization"
)

// Deps are the API's collaborators and settings.
type Deps struct {
	Version string
	Auth    *auth.Service
	Orgs    *organization.Service
	Catalog *catalog.Service
	Entries *entries.Service
	// ExternalOrigin is the normalized origin browsers use; empty only in development.
	ExternalOrigin string
	Dev            bool
	Trusted        []netip.Prefix
	Logger         *slog.Logger
}

func (d Deps) logger() *slog.Logger {
	if d.Logger != nil {
		return d.Logger
	}
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// Router returns the /api/v1 router. Mount it at /api/v1.
func Router(deps Deps) http.Handler {
	h := &handlers{Deps: deps, log: deps.logger()}
	r := chi.NewRouter()
	r.NotFound(NotFound)
	r.MethodNotAllowed(MethodNotAllowed)
	r.Use(rejectAuthorization, h.originChecks)

	r.Get("/meta", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, struct {
			APIVersion string `json:"api_version"`
			Version    string `json:"version"`
		}{"v1", deps.Version})
	})
	r.Post("/auth/login", h.login)
	r.Post("/auth/logout", h.logout)

	r.Group(func(r chi.Router) {
		r.Use(h.requireSession)
		r.Get("/me", h.me)
		r.Get("/me/preferences", h.getPreferences)
		r.Patch("/me/preferences", h.patchPreferences)
		r.Get("/organizations", h.listOrganizations)
		r.Group(func(r chi.Router) {
			r.Use(organization.Middleware(deps.Orgs, h.internalError))
			r.Get("/organizations/{orgId}", h.getOrganization)
			r.Get("/organizations/{orgId}/members", h.listMembers)
			r.Patch("/organizations/{orgId}", h.patchOrganization)

			r.Get("/organizations/{orgId}/customers", h.listCustomers)
			r.Post("/organizations/{orgId}/customers", h.createCustomer)
			r.Get("/organizations/{orgId}/customers/{id}", h.getCustomer)
			r.Patch("/organizations/{orgId}/customers/{id}", h.patchCustomer)
			r.Post("/organizations/{orgId}/customers/{id}/archive", h.archiveCustomer)
			r.Post("/organizations/{orgId}/customers/{id}/restore", h.restoreCustomer)

			r.Get("/organizations/{orgId}/projects", h.listProjects)
			r.Post("/organizations/{orgId}/projects", h.createProject)
			r.Get("/organizations/{orgId}/projects/{id}", h.getProject)
			r.Patch("/organizations/{orgId}/projects/{id}", h.patchProject)
			r.Post("/organizations/{orgId}/projects/{id}/archive", h.archiveProject)
			r.Post("/organizations/{orgId}/projects/{id}/restore", h.restoreProject)
			r.Get("/organizations/{orgId}/projects/{id}/work-type-rules", h.listRules)
			r.Put("/organizations/{orgId}/projects/{id}/work-type-rules/{workTypeId}", h.putRule)

			r.Get("/organizations/{orgId}/work-types", h.listWorkTypes)
			r.Post("/organizations/{orgId}/work-types", h.createWorkType)
			r.Get("/organizations/{orgId}/work-types/{id}", h.getWorkType)
			r.Patch("/organizations/{orgId}/work-types/{id}", h.patchWorkType)
			r.Post("/organizations/{orgId}/work-types/{id}/archive", h.archiveWorkType)
			r.Post("/organizations/{orgId}/work-types/{id}/restore", h.restoreWorkType)

			r.Get("/organizations/{orgId}/routes", h.listRoutes)
			r.Post("/organizations/{orgId}/routes", h.createRoute)
			r.Get("/organizations/{orgId}/routes/{id}", h.getRoute)
			r.Patch("/organizations/{orgId}/routes/{id}", h.patchRoute)
			r.Post("/organizations/{orgId}/routes/{id}/archive", h.archiveRoute)
			r.Post("/organizations/{orgId}/routes/{id}/restore", h.restoreRoute)

			r.Get("/organizations/{orgId}/week", h.getWeek)
			r.Get("/organizations/{orgId}/entries", h.listEntries)
			r.Get("/organizations/{orgId}/entries/{kind}/{id}/history", h.entryHistory)
			r.Get("/organizations/{orgId}/exports/entries.csv", h.exportEntries)
			r.Post("/organizations/{orgId}/registrations", h.createRegistration)

			r.Post("/organizations/{orgId}/time-entries", h.createTimeEntry)
			r.Get("/organizations/{orgId}/time-entries/{id}", h.getTimeEntry)
			r.Patch("/organizations/{orgId}/time-entries/{id}", h.patchTimeEntry)
			r.Delete("/organizations/{orgId}/time-entries/{id}", h.deleteTimeEntry)
			r.Post("/organizations/{orgId}/time-entries/{id}/restore", h.restoreTimeEntry)

			r.Post("/organizations/{orgId}/mileage-entries", h.createMileageEntry)
			r.Get("/organizations/{orgId}/mileage-entries/{id}", h.getMileageEntry)
			r.Patch("/organizations/{orgId}/mileage-entries/{id}", h.patchMileageEntry)
			r.Delete("/organizations/{orgId}/mileage-entries/{id}", h.deleteMileageEntry)
			r.Post("/organizations/{orgId}/mileage-entries/{id}/restore", h.restoreMileageEntry)
		})
	})
	return r
}
