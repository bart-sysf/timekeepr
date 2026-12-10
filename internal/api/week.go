package api

import (
	"errors"
	"net/http"

	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/ids"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/timing"
)

// getWeek answers one member's week, by default the session user's current one.
func (h *handlers) getWeek(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	start, userID := q.Get("start"), principal(r).UserID
	if q.Has("start") {
		if _, ok := timing.ParseDate(start); !ok {
			badQuery(w)
			return
		}
	}
	if q.Has("user_id") {
		if userID = q.Get("user_id"); !ids.Valid(userID) {
			badQuery(w)
			return
		}
	}
	out, err := h.Entries.Week(r.Context(), entryOrg(organization.FromContext(r.Context())), access(r), userID, start)
	switch {
	case errors.Is(err, entries.ErrBadWeek):
		badQuery(w)
	case err != nil:
		h.entriesError(w, r, err)
	default:
		writeJSON(w, http.StatusOK, out)
	}
}
