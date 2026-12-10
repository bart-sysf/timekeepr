package api

import (
	"net/http"
	"strings"

	"github.com/bart-sysf/timekeepr/internal/organization"
)

// download sends the CSV headers with the first byte, so an error before any
// output can still answer with the JSON envelope.
type download struct {
	w        http.ResponseWriter
	filename string
	started  bool
}

func (d *download) Write(p []byte) (int, error) {
	if !d.started {
		d.started = true
		h := d.w.Header()
		h.Set("Content-Type", "text/csv; charset=utf-8")
		h.Set("Content-Disposition", `attachment; filename="`+d.filename+`"`)
		h.Set("Cache-Control", "no-store")
	}
	return d.w.Write(p)
}

func (h *handlers) exportEntries(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Has("limit") || q.Has("offset") || q.Has("sort") {
		badQuery(w)
		return
	}
	f, ok := entryFilter(w, r)
	if !ok {
		return
	}
	org := organization.FromContext(r.Context())
	today := strings.ReplaceAll(h.Entries.Today(org.Timezone), "-", "")
	out := &download{w: w, filename: "timekeepr-entries-" + org.Slug + "-" + today + ".csv"}
	if err := h.Entries.WriteCSV(r.Context(), out, org.ID, access(r), f); err != nil {
		if out.started {
			h.log.Warn("export interrupted", "error", err, "path", r.URL.Path)
			return
		}
		h.entriesError(w, r, err)
	}
}
