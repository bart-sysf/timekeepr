package api

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

// The token routes are for browser sessions only and always act on the
// session user's own tokens.

func (h *handlers) tokenError(w http.ResponseWriter, r *http.Request, err error) {
	var fe *catalog.FieldError
	switch {
	case errors.Is(err, tokens.ErrNotFound):
		NotFound(w, r)
	case errors.As(err, &fe):
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", msgValidation, []FieldError{{Field: fe.Field, Code: fe.Code}})
	default:
		h.internalError(w, r, err)
	}
}

func (h *handlers) listTokens(w http.ResponseWriter, r *http.Request) {
	items, err := h.Tokens.List(r.Context(), organization.FromContext(r.Context()).ID, principal(r).UserID)
	if err != nil {
		h.tokenError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Items []tokens.Token `json:"items"`
	}{items})
}

func (h *handlers) createToken(w http.ResponseWriter, r *http.Request) {
	org := organization.FromContext(r.Context())
	if !organization.RequireWritable(w, org) {
		return
	}
	var in struct {
		Label     string `json:"label"`
		Preset    string `json:"preset"`
		ExpiresIn *int   `json:"expires_in_days"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	days := 0 // not sent
	if in.ExpiresIn != nil {
		if days = *in.ExpiresIn; days == 0 {
			days = -1
		}
	}
	out, err := h.Tokens.Create(r.Context(), org.ID, principal(r).UserID, in.Label, in.Preset, days)
	if err != nil {
		h.tokenError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (h *handlers) revokeToken(w http.ResponseWriter, r *http.Request) {
	out, err := h.Tokens.Revoke(r.Context(), organization.FromContext(r.Context()).ID, principal(r).UserID, chi.URLParam(r, "id"))
	if err != nil {
		h.tokenError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
