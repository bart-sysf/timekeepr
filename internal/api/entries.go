package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/idempotency"
	"github.com/bart-sysf/timekeepr/internal/ids"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/timing"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

const (
	idempotencyHeader = "Idempotency-Key"
	replayedHeader    = "Idempotency-Replayed"
	maxSearchRunes    = 100
	maxKeyLength      = 255
)

// EntryError describes the response to an entry service error, for REST and
// MCP alike. ok is false for an unexpected error, whose cause is never shown.
func EntryError(err error) (status int, code, message string, fields []FieldError, ok bool) {
	var fe *catalog.FieldError
	switch {
	case errors.Is(err, entries.ErrNotFound):
		return http.StatusNotFound, "not_found", "Not found.", nil, true
	case errors.Is(err, entries.ErrForbidden):
		return http.StatusForbidden, "forbidden", msgForbidden, nil, true
	case errors.Is(err, entries.ErrVersionConflict):
		return http.StatusConflict, "version_conflict", "This record was changed by someone else.", nil, true
	case errors.Is(err, entries.ErrProcessed):
		return http.StatusConflict, "entry_processed", "This entry is processed. Reopen it first.", nil, true
	case errors.Is(err, idempotency.ErrKeyReused):
		return http.StatusConflict, "idempotency_key_reused", "This idempotency key was used with a different request.", nil, true
	case errors.Is(err, entries.ErrExportTooLarge):
		return http.StatusUnprocessableEntity, "export_too_large", "The export has more than 50,000 entries. Narrow the filters.", nil, true
	case errors.Is(err, entries.ErrBusy):
		return http.StatusTooManyRequests, "rate_limited", msgLargeReads, nil, true
	case errors.As(err, &fe):
		return http.StatusUnprocessableEntity, "validation_failed", msgValidation, []FieldError{{Field: fe.Field, Code: fe.Code}}, true
	}
	return 0, "", "", nil, false
}

// entriesError answers an entry service error.
func (h *handlers) entriesError(w http.ResponseWriter, r *http.Request, err error) {
	var stale *entries.StaleError
	if errors.As(err, &stale) {
		writeStale(w, stale)
		return
	}
	status, code, message, fields, ok := EntryError(err)
	if !ok {
		h.internalError(w, r, err)
		return
	}
	if status == http.StatusTooManyRequests {
		writeRateLimited(w, largeReadRetry, message)
		return
	}
	WriteError(w, status, code, message, fields)
}

// access limits an agent token to its owner's entries. Sessions and
// agent-reports tokens read what a member reads.
func access(r *http.Request) entries.Access {
	if p := principal(r); p.IsToken() && p.Preset != tokens.PresetReports {
		return entries.Access{OwnerID: p.UserID}
	}
	return entries.Access{}
}

func entryOrg(org organization.Org) entries.Org {
	return entries.Org{ID: org.ID, Timezone: org.Timezone}
}

func renderJSON(v any) ([]byte, error) {
	var b bytes.Buffer
	err := json.NewEncoder(&b).Encode(v)
	return b.Bytes(), err
}

// ValidIdempotencyKey reports whether key is 1 to 255 visible ASCII characters.
func ValidIdempotencyKey(key string) bool {
	if len(key) < 1 || len(key) > maxKeyLength {
		return false
	}
	for i := range len(key) {
		if key[i] < 0x21 || key[i] > 0x7e {
			return false
		}
	}
	return true
}

// readBody reads at most limit bytes and leaves the body to be decoded again.
// It answers the request and returns false on failure.
func readBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			WriteError(w, http.StatusRequestEntityTooLarge, "request_too_large", msgTooLarge, nil)
		} else {
			WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body.", nil)
		}
		return nil, false
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	return raw, true
}

// idempotencyOf describes a request that carries an idempotency key with a
// digest of its raw body, and returns nil without one. It answers the request
// and returns false for a malformed key.
func idempotencyOf(w http.ResponseWriter, r *http.Request, orgID, operation string, raw []byte) (*entries.Idempotency, bool) {
	keys := r.Header.Values(idempotencyHeader)
	if len(keys) == 0 {
		return nil, true
	}
	if len(keys) != 1 || !ValidIdempotencyKey(keys[0]) {
		WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid Idempotency-Key header.", nil)
		return nil, false
	}
	caller := principal(r)
	digest := sha256.Sum256(raw)
	scope := "user:" + caller.UserID
	if caller.IsToken() {
		scope = "token:" + caller.TokenID
	}
	return &entries.Idempotency{
		Scope:  idempotency.Scope{OrgID: orgID, Principal: scope, Operation: operation, Key: keys[0]},
		Digest: hex.EncodeToString(digest[:]),
		Render: renderJSON,
	}, true
}

// decodeCreate decodes a create body and its idempotency key, which a token
// request must carry. It answers the request and returns false on failure.
func decodeCreate(w http.ResponseWriter, r *http.Request, orgID, operation string, dst any) (*entries.Idempotency, bool) {
	raw, ok := readBody(w, r, maxBodyBytes)
	if !ok || !decodeJSON(w, r, dst) {
		return nil, false
	}
	idem, ok := idempotencyOf(w, r, orgID, operation, raw)
	if ok && idem == nil && principal(r).IsToken() {
		WriteError(w, http.StatusBadRequest, "idempotency_key_required", "Idempotency-Key is required for token requests.", nil)
		return nil, false
	}
	return idem, ok
}

// writeCreated answers a create: the stored bytes of an idempotent one, so
// that a retry gets exactly the same body.
func writeCreated(w http.ResponseWriter, v any, stored *entries.Stored) {
	if stored == nil {
		writeJSON(w, http.StatusCreated, v)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if stored.Replayed {
		w.Header().Set(replayedHeader, "true")
	}
	w.WriteHeader(stored.Status)
	_, _ = w.Write(stored.Body)
}

// queryVersion reads the required ?version= of a DELETE.
func queryVersion(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if !r.URL.Query().Has("version") {
		return needVersion(w, nil)
	}
	v, err := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64)
	if err != nil {
		badQuery(w)
		return 0, false
	}
	return v, true
}

// Time entries.

func (h *handlers) createTimeEntry(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in entries.TimeFields
	idem, ok := decodeCreate(w, r, org.ID, "time_entries.create", &in)
	if !ok {
		return
	}
	out, stored, err := h.Entries.CreateTime(r.Context(), entryOrg(org), actor, in, idem)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeCreated(w, out, stored)
}

func (h *handlers) getTimeEntry(w http.ResponseWriter, r *http.Request) {
	out, err := h.Entries.GetTime(r.Context(), organization.FromContext(r.Context()).ID, chi.URLParam(r, "id"), access(r))
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) patchTimeEntry(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Version *int64 `json:"version"`
		entries.TimeFields
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	version, ok := needVersion(w, in.Version)
	if !ok {
		return
	}
	out, err := h.Entries.UpdateTime(r.Context(), entryOrg(org), chi.URLParam(r, "id"), actor, version, in.TimeFields)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) deleteTimeEntry(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	version, ok := queryVersion(w, r)
	if !ok {
		return
	}
	out, err := h.Entries.DeleteTime(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) restoreTimeEntry(w http.ResponseWriter, r *http.Request) {
	org, actor, version, ok := h.versionWrite(w, r)
	if !ok {
		return
	}
	out, err := h.Entries.RestoreTime(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// Mileage entries.

func (h *handlers) createMileageEntry(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in entries.MileageCreate
	idem, ok := decodeCreate(w, r, org.ID, "mileage_entries.create", &in)
	if !ok {
		return
	}
	out, stored, err := h.Entries.CreateMileage(r.Context(), org.ID, actor, in, idem)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeCreated(w, out, stored)
}

func (h *handlers) getMileageEntry(w http.ResponseWriter, r *http.Request) {
	out, err := h.Entries.GetMileage(r.Context(), organization.FromContext(r.Context()).ID, chi.URLParam(r, "id"), access(r))
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) patchMileageEntry(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Version *int64 `json:"version"`
		entries.MileageFields
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	version, ok := needVersion(w, in.Version)
	if !ok {
		return
	}
	out, err := h.Entries.UpdateMileage(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version, in.MileageFields)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) deleteMileageEntry(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	version, ok := queryVersion(w, r)
	if !ok {
		return
	}
	out, err := h.Entries.DeleteMileage(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) restoreMileageEntry(w http.ResponseWriter, r *http.Request) {
	org, actor, version, ok := h.versionWrite(w, r)
	if !ok {
		return
	}
	out, err := h.Entries.RestoreMileage(r.Context(), org.ID, chi.URLParam(r, "id"), actor, version)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// Registrations, the unified list and history.

func (h *handlers) createRegistration(w http.ResponseWriter, r *http.Request) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	var in struct {
		Time    *entries.TimeFields    `json:"time"`
		Mileage *entries.MileageCreate `json:"mileage"`
	}
	idem, ok := decodeCreate(w, r, org.ID, "registrations.create", &in)
	if !ok {
		return
	}
	out, stored, err := h.Entries.Register(r.Context(), entryOrg(org), actor, in.Time, in.Mileage, idem)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeCreated(w, out, stored)
}

// entryFilter parses the filters shared by the list and the export. It answers
// 400 on a malformed value.
func entryFilter(w http.ResponseWriter, r *http.Request) (entries.Filter, bool) {
	q := r.URL.Query()
	var f entries.Filter
	ok := true
	read := func(name string, dst *string, valid func(string) bool) {
		if !q.Has(name) {
			return
		}
		*dst = q.Get(name)
		ok = ok && valid(*dst)
	}
	oneOf := func(values ...string) func(string) bool {
		return func(v string) bool {
			for _, want := range values {
				if v == want {
					return true
				}
			}
			return false
		}
	}
	date := func(v string) bool { _, ok := timing.ParseDate(v); return ok }
	read("kind", &f.Kind, oneOf(entries.KindTime, entries.KindMileage))
	read("date_from", &f.DateFrom, date)
	read("date_to", &f.DateTo, date)
	read("user_id", &f.UserID, ids.Valid)
	read("customer_id", &f.Customer, func(v string) bool { return v == "none" || ids.Valid(v) })
	read("project_id", &f.ProjectID, ids.Valid)
	read("work_type_id", &f.WorkTypeID, ids.Valid)
	read("state", &f.State, oneOf(entries.StateNonBillable, entries.StateUnprocessed, entries.StateProcessed, entries.StateBillable))
	read("q", &f.Query, func(v string) bool { return utf8.RuneCountInString(strings.TrimSpace(v)) <= maxSearchRunes })
	if !ok || (f.DateFrom != "" && f.DateTo != "" && f.DateFrom > f.DateTo) {
		badQuery(w)
		return f, false
	}
	return f, true
}

func (h *handlers) listEntries(w http.ResponseWriter, r *http.Request) {
	f, ok := entryFilter(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	p := entries.ListParams{Filter: f, Limit: 50}
	if q.Has("sort") {
		switch q.Get("sort") {
		case "date_asc":
			p.Ascending = true
		case "date_desc":
		default:
			badQuery(w)
			return
		}
	}
	if q.Has("limit") {
		n, err := strconv.Atoi(q.Get("limit"))
		if err != nil || n < 1 || n > 200 {
			badQuery(w)
			return
		}
		p.Limit = n
	}
	if q.Has("offset") {
		n, err := strconv.Atoi(q.Get("offset"))
		if err != nil || n < 0 {
			badQuery(w)
			return
		}
		p.Offset = n
	}
	out, err := h.Entries.List(r.Context(), organization.FromContext(r.Context()).ID, access(r), p)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) entryHistory(w http.ResponseWriter, r *http.Request) {
	items, err := h.Entries.History(r.Context(), organization.FromContext(r.Context()).ID, chi.URLParam(r, "kind"), chi.URLParam(r, "id"), access(r))
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Items []entries.HistoryItem `json:"items"`
	}{items})
}
