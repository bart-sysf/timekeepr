package api

import (
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/organization"
)

// large runs next while it holds a place for a read that loads many entries.
func (h *handlers) large(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		release, err := h.Entries.LargeRead(r.Context(), principal(r).IsToken())
		if err != nil {
			h.entriesError(w, r, err)
			return
		}
		defer release()
		next(w, r)
	}
}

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

// rejectParams answers 400 when the query has one of the names.
func rejectParams(w http.ResponseWriter, r *http.Request, names ...string) bool {
	if slices.ContainsFunc(names, r.URL.Query().Has) {
		badQuery(w)
		return false
	}
	return true
}

// breakdownParams parses the parameters of the breakdown and its export.
func breakdownParams(w http.ResponseWriter, r *http.Request) (entries.BreakdownParams, bool) {
	var p entries.BreakdownParams
	if !rejectParams(w, r, "q", "limit", "offset", "sort") {
		return p, false
	}
	f, ok := entryFilter(w, r)
	if !ok {
		return p, false
	}
	p = entries.BreakdownParams{Filter: f, GroupBy: r.URL.Query().Get("group_by")}
	switch p.GroupBy {
	case entries.GroupMonth, entries.GroupCustomer, entries.GroupProject, entries.GroupWorkType, entries.GroupUser:
	default:
		badQuery(w)
		return p, false
	}
	// A report by or of a work type has no mileage to ask for.
	noMileage := p.GroupBy == entries.GroupWorkType || f.WorkTypeID != ""
	if f.DateFrom == "" || f.DateTo == "" || (f.Kind == entries.KindMileage && noMileage) {
		badQuery(w)
		return p, false
	}
	return p, true
}

// tripLogParams parses the parameters of the trip log and its export.
func tripLogParams(w http.ResponseWriter, r *http.Request) (entries.SummaryParams, bool) {
	var p entries.SummaryParams
	if !rejectParams(w, r, "q", "limit", "offset", "sort", "kind", "customer_id", "project_id", "work_type_id", "state") {
		return p, false
	}
	f, ok := entryFilter(w, r)
	if !ok {
		return p, false
	}
	if f.DateFrom == "" || f.DateTo == "" {
		badQuery(w)
		return p, false
	}
	return entries.SummaryParams{DateFrom: f.DateFrom, DateTo: f.DateTo, UserID: f.UserID}, true
}

func (h *handlers) breakdown(w http.ResponseWriter, r *http.Request) (entries.Breakdown, bool) {
	p, ok := breakdownParams(w, r)
	if !ok {
		return entries.Breakdown{}, false
	}
	out, err := h.Entries.Breakdown(r.Context(), organization.FromContext(r.Context()).ID, access(r), p)
	if err != nil {
		h.entriesError(w, r, err)
		return out, false
	}
	return out, true
}

func (h *handlers) tripLog(w http.ResponseWriter, r *http.Request) (entries.TripLog, bool) {
	p, ok := tripLogParams(w, r)
	if !ok {
		return entries.TripLog{}, false
	}
	out, err := h.Entries.TripLog(r.Context(), organization.FromContext(r.Context()).ID, access(r), p)
	if err != nil {
		h.entriesError(w, r, err)
		return out, false
	}
	return out, true
}

func (h *handlers) getBreakdown(w http.ResponseWriter, r *http.Request) {
	if out, ok := h.breakdown(w, r); ok {
		writeJSON(w, http.StatusOK, out)
	}
}

func (h *handlers) getTripLog(w http.ResponseWriter, r *http.Request) {
	if out, ok := h.tripLog(w, r); ok {
		writeJSON(w, http.StatusOK, out)
	}
}

// sendReport downloads a report that has been read, as
// timekeepr-<name>-<org>-<from>-<to>.csv.
func (h *handlers) sendReport(w http.ResponseWriter, r *http.Request, name, from, to string, write func(io.Writer) error) {
	compact := func(date string) string { return strings.ReplaceAll(date, "-", "") }
	filename := "timekeepr-" + name + "-" + organization.FromContext(r.Context()).Slug + "-" + compact(from) + "-" + compact(to) + ".csv"
	if err := write(&download{w: w, filename: filename}); err != nil {
		h.log.Warn("export interrupted", "error", err, "path", r.URL.Path)
	}
}

func (h *handlers) exportBreakdown(w http.ResponseWriter, r *http.Request) {
	if out, ok := h.breakdown(w, r); ok {
		h.sendReport(w, r, "breakdown-"+out.GroupBy, out.DateFrom, out.DateTo, func(dst io.Writer) error {
			return h.Entries.WriteBreakdownCSV(r.Context(), dst, out)
		})
	}
}

func (h *handlers) exportTripLog(w http.ResponseWriter, r *http.Request) {
	if out, ok := h.tripLog(w, r); ok {
		h.sendReport(w, r, "trip-log", out.DateFrom, out.DateTo, func(dst io.Writer) error {
			return h.Entries.WriteTripLogCSV(r.Context(), dst, out)
		})
	}
}
