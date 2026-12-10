package api

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/ids"
	"github.com/bart-sysf/timekeepr/internal/organization"
)

// targetYear parses a year a target can be set for.
func targetYear(s string) (int64, bool) {
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n >= 1900 && n <= 9999
}

func (h *handlers) listTargets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	year, ok := targetYear(q.Get("year"))
	userID := q.Get("user_id")
	if !ok || (q.Has("user_id") && !ids.Valid(userID)) {
		badQuery(w)
		return
	}
	out, err := h.Entries.Targets(r.Context(), organization.FromContext(r.Context()).ID, access(r), year, userID)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// targetWrite checks what every target write needs: a writable organization,
// then a path that can name a target.
func (h *handlers) targetWrite(w http.ResponseWriter, r *http.Request) (organization.Org, catalog.Actor, string, int64, bool) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return org, actor, "", 0, false
	}
	userID := chi.URLParam(r, "userId")
	year, ok := targetYear(chi.URLParam(r, "year"))
	if !ok || !ids.Valid(userID) {
		NotFound(w, r)
		return org, actor, "", 0, false
	}
	return org, actor, userID, year, true
}

func (h *handlers) putTarget(w http.ResponseWriter, r *http.Request) {
	org, actor, userID, year, ok := h.targetWrite(w, r)
	if !ok {
		return
	}
	var in struct {
		TargetMinutes *int64 `json:"target_minutes"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := h.Entries.SetTarget(r.Context(), org.ID, actor, userID, year, in.TargetMinutes)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) deleteTarget(w http.ResponseWriter, r *http.Request) {
	org, actor, userID, year, ok := h.targetWrite(w, r)
	if !ok {
		return
	}
	if err := h.Entries.RemoveTarget(r.Context(), org.ID, actor, userID, year); err != nil {
		h.entriesError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
