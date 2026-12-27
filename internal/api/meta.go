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
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

// Deps are the API's collaborators and settings.
type Deps struct {
	Version string
	Auth    *auth.Service
	Orgs    *organization.Service
	Catalog *catalog.Service
	Entries *entries.Service
	Tokens  *tokens.Service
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
	r, _ := newRouter(deps)
	return r
}

// newRouter also returns the handlers, whose rules tests check.
func newRouter(deps Deps) (chi.Router, *handlers) {
	h := &handlers{Deps: deps, log: deps.logger(), rules: map[string]rule{}}
	r := chi.NewRouter()
	r.NotFound(routeNotFound)
	r.MethodNotAllowed(MethodNotAllowed)
	r.Use(h.originChecks)

	h.route(r, http.MethodGet, "/meta", ruleAny, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, struct {
			APIVersion string `json:"api_version"`
			Version    string `json:"version"`
		}{"v1", deps.Version})
	})
	h.route(r, http.MethodPost, "/auth/login", ruleSession, h.login)
	h.route(r, http.MethodPost, "/auth/logout", ruleSession, h.logout)

	r.Group(func(r chi.Router) {
		r.Use(h.requireAuth)
		h.route(r, http.MethodGet, "/me", ruleAny, h.me)
		h.route(r, http.MethodGet, "/me/preferences", ruleSession, h.getPreferences)
		h.route(r, http.MethodPatch, "/me/preferences", ruleSession, h.patchPreferences)
		h.route(r, http.MethodGet, "/organizations", ruleAny, h.listOrganizations)
		r.Group(func(r chi.Router) {
			r.Use(organization.Middleware(deps.Orgs, h.internalError))
			h.route(r, http.MethodGet, "/organizations/{orgId}", ruleAny, h.getOrganization)
			h.route(r, http.MethodGet, "/organizations/{orgId}/members", ruleReports, h.listMembers)
			h.route(r, http.MethodPatch, "/organizations/{orgId}", ruleSession, h.patchOrganization)

			h.route(r, http.MethodGet, "/organizations/{orgId}/customers", ruleAny, h.listCustomers)
			h.route(r, http.MethodPost, "/organizations/{orgId}/customers", ruleSession, h.createCustomer)
			h.route(r, http.MethodGet, "/organizations/{orgId}/customers/{id}", ruleAny, h.getCustomer)
			h.route(r, http.MethodPatch, "/organizations/{orgId}/customers/{id}", ruleSession, h.patchCustomer)
			h.route(r, http.MethodPost, "/organizations/{orgId}/customers/{id}/archive", ruleSession, h.archiveCustomer)
			h.route(r, http.MethodPost, "/organizations/{orgId}/customers/{id}/restore", ruleSession, h.restoreCustomer)

			h.route(r, http.MethodGet, "/organizations/{orgId}/projects", ruleAny, h.listProjects)
			h.route(r, http.MethodPost, "/organizations/{orgId}/projects", ruleSession, h.createProject)
			h.route(r, http.MethodGet, "/organizations/{orgId}/projects/{id}", ruleAny, h.getProject)
			h.route(r, http.MethodPatch, "/organizations/{orgId}/projects/{id}", ruleSession, h.patchProject)
			h.route(r, http.MethodPost, "/organizations/{orgId}/projects/{id}/archive", ruleSession, h.archiveProject)
			h.route(r, http.MethodPost, "/organizations/{orgId}/projects/{id}/restore", ruleSession, h.restoreProject)
			h.route(r, http.MethodGet, "/organizations/{orgId}/projects/{id}/work-type-rules", ruleAny, h.listRules)
			h.route(r, http.MethodPut, "/organizations/{orgId}/projects/{id}/work-type-rules/{workTypeId}", ruleSession, h.putRule)

			h.route(r, http.MethodGet, "/organizations/{orgId}/work-types", ruleAny, h.listWorkTypes)
			h.route(r, http.MethodPost, "/organizations/{orgId}/work-types", ruleSession, h.createWorkType)
			h.route(r, http.MethodGet, "/organizations/{orgId}/work-types/{id}", ruleAny, h.getWorkType)
			h.route(r, http.MethodPatch, "/organizations/{orgId}/work-types/{id}", ruleSession, h.patchWorkType)
			h.route(r, http.MethodPost, "/organizations/{orgId}/work-types/{id}/archive", ruleSession, h.archiveWorkType)
			h.route(r, http.MethodPost, "/organizations/{orgId}/work-types/{id}/restore", ruleSession, h.restoreWorkType)

			h.route(r, http.MethodGet, "/organizations/{orgId}/routes", ruleAny, h.listRoutes)
			h.route(r, http.MethodPost, "/organizations/{orgId}/routes", ruleSession, h.createRoute)
			h.route(r, http.MethodGet, "/organizations/{orgId}/routes/{id}", ruleAny, h.getRoute)
			h.route(r, http.MethodPatch, "/organizations/{orgId}/routes/{id}", ruleSession, h.patchRoute)
			h.route(r, http.MethodPost, "/organizations/{orgId}/routes/{id}/archive", ruleSession, h.archiveRoute)
			h.route(r, http.MethodPost, "/organizations/{orgId}/routes/{id}/restore", ruleSession, h.restoreRoute)

			h.route(r, http.MethodGet, "/organizations/{orgId}/api-tokens", ruleSession, h.listTokens)
			h.route(r, http.MethodPost, "/organizations/{orgId}/api-tokens", ruleSession, h.createToken)
			h.route(r, http.MethodPost, "/organizations/{orgId}/api-tokens/{id}/revoke", ruleSession, h.revokeToken)

			h.route(r, http.MethodGet, "/organizations/{orgId}/billing", ruleEntriesRead, h.large(h.getBilling))
			h.route(r, http.MethodGet, "/organizations/{orgId}/billing/selection", ruleSession, h.large(h.getSelection))
			h.route(r, http.MethodPost, "/organizations/{orgId}/billing/process", ruleSession, h.processEntries)
			h.route(r, http.MethodPost, "/organizations/{orgId}/billing/reopen", ruleSession, h.reopenEntries)

			h.route(r, http.MethodGet, "/organizations/{orgId}/week", ruleEntriesRead, h.getWeek)
			h.route(r, http.MethodGet, "/organizations/{orgId}/entries", ruleEntriesRead, h.listEntries)
			h.route(r, http.MethodGet, "/organizations/{orgId}/entries/{kind}/{id}/history", ruleEntriesRead, h.entryHistory)
			h.route(r, http.MethodGet, "/organizations/{orgId}/exports/entries.csv", ruleEntriesRead, h.large(h.exportEntries))
			h.route(r, http.MethodPost, "/organizations/{orgId}/registrations", ruleEntriesWrite, h.createRegistration)
			h.route(r, http.MethodGet, "/organizations/{orgId}/reports/summary", ruleEntriesRead, h.large(h.getSummary))
			h.route(r, http.MethodGet, "/organizations/{orgId}/reports/outstanding", ruleEntriesRead, h.large(h.getOutstanding))
			h.route(r, http.MethodGet, "/organizations/{orgId}/reports/breakdown", ruleEntriesRead, h.large(h.getBreakdown))
			h.route(r, http.MethodGet, "/organizations/{orgId}/reports/trip-log", ruleEntriesRead, h.large(h.getTripLog))
			h.route(r, http.MethodGet, "/organizations/{orgId}/exports/breakdown.csv", ruleEntriesRead, h.large(h.exportBreakdown))
			h.route(r, http.MethodGet, "/organizations/{orgId}/exports/trip-log.csv", ruleEntriesRead, h.large(h.exportTripLog))

			h.route(r, http.MethodGet, "/organizations/{orgId}/annual-hours-targets", ruleEntriesRead, h.listTargets)
			h.route(r, http.MethodPut, "/organizations/{orgId}/annual-hours-targets/{userId}/{year}", ruleSession, h.putTarget)
			h.route(r, http.MethodDelete, "/organizations/{orgId}/annual-hours-targets/{userId}/{year}", ruleSession, h.deleteTarget)

			h.route(r, http.MethodPost, "/organizations/{orgId}/time-entries", ruleEntriesWrite, h.createTimeEntry)
			h.route(r, http.MethodGet, "/organizations/{orgId}/time-entries/{id}", ruleEntriesRead, h.getTimeEntry)
			h.route(r, http.MethodPatch, "/organizations/{orgId}/time-entries/{id}", ruleEntriesWrite, h.patchTimeEntry)
			h.route(r, http.MethodDelete, "/organizations/{orgId}/time-entries/{id}", ruleSession, h.deleteTimeEntry)
			h.route(r, http.MethodPost, "/organizations/{orgId}/time-entries/{id}/restore", ruleSession, h.restoreTimeEntry)

			h.route(r, http.MethodPost, "/organizations/{orgId}/mileage-entries", ruleEntriesWrite, h.createMileageEntry)
			h.route(r, http.MethodGet, "/organizations/{orgId}/mileage-entries/{id}", ruleEntriesRead, h.getMileageEntry)
			h.route(r, http.MethodPatch, "/organizations/{orgId}/mileage-entries/{id}", ruleEntriesWrite, h.patchMileageEntry)
			h.route(r, http.MethodDelete, "/organizations/{orgId}/mileage-entries/{id}", ruleSession, h.deleteMileageEntry)
			h.route(r, http.MethodPost, "/organizations/{orgId}/mileage-entries/{id}/restore", ruleSession, h.restoreMileageEntry)
		})
	})
	return r, h
}
