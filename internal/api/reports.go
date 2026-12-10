package api

import (
	"net/http"

	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/organization"
)

// getSummary totals a period. Both dates are required; a missing or malformed
// value is a 400, a period over a year a 422.
func (h *handlers) getSummary(w http.ResponseWriter, r *http.Request) {
	f, ok := entryFilter(w, r)
	if !ok {
		return
	}
	if f.DateFrom == "" || f.DateTo == "" {
		badQuery(w)
		return
	}
	out, err := h.Entries.Summary(r.Context(), organization.FromContext(r.Context()).ID, access(r),
		entries.SummaryParams{DateFrom: f.DateFrom, DateTo: f.DateTo, UserID: f.UserID})
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// getOutstanding totals the billable work that is not processed.
func (h *handlers) getOutstanding(w http.ResponseWriter, r *http.Request) {
	f, ok := entryFilter(w, r)
	if !ok {
		return
	}
	out, err := h.Entries.Outstanding(r.Context(), organization.FromContext(r.Context()).ID, access(r), f.UserID)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
