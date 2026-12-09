// Package api serves the JSON REST API under /api/v1.
package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/netip"

	"github.com/go-chi/chi/v5"

	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/organization"
)

// Deps are the API's collaborators and settings.
type Deps struct {
	Version string
	Auth    *auth.Service
	Orgs    *organization.Service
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
		})
	})
	return r
}
