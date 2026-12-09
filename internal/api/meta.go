// Package api serves the JSON REST API under /api/v1.
package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

// Router returns the /api/v1 router. Mount it at /api/v1.
func Router(version string) http.Handler {
	r := chi.NewRouter()
	r.NotFound(NotFound)
	r.MethodNotAllowed(MethodNotAllowed)
	r.Get("/meta", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, struct {
			APIVersion string `json:"api_version"`
			Version    string `json:"version"`
		}{"v1", version})
	})
	return r
}
