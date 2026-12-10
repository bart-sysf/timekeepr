package api

import (
	"net/http"
	"slices"

	"github.com/bart-sysf/timekeepr/internal/organization"
)

func (h *handlers) listOrganizations(w http.ResponseWriter, r *http.Request) {
	items, err := h.Orgs.ListForUser(r.Context(), principal(r).UserID)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	if p := principal(r); p.IsToken() {
		items = slices.DeleteFunc(items, func(o organization.Org) bool { return o.ID != p.TokenOrgID })
	}
	writeJSON(w, http.StatusOK, struct {
		Items []organization.Org `json:"items"`
	}{items})
}

func (h *handlers) getOrganization(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, organization.FromContext(r.Context()))
}

func (h *handlers) listMembers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	includeRemoved := q.Get("include_removed")
	if q.Has("include_removed") && includeRemoved != "true" && includeRemoved != "false" {
		badQuery(w)
		return
	}
	items, err := h.Orgs.Members(r.Context(), organization.FromContext(r.Context()).ID, includeRemoved == "true")
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Items []organization.Member `json:"items"`
	}{items})
}
