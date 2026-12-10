package api

import (
	"context"
	"net/http"
	"strconv"

	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/ids"
	"github.com/bart-sysf/timekeepr/internal/organization"
)

// maxBillingBodyBytes lets a batch of entries.MaxBatch items fit. Only process
// and reopen accept it.
const maxBillingBodyBytes = 128 << 10

// billingFilter is the entry filter limited to billable states, unprocessed
// when none is sent.
func billingFilter(w http.ResponseWriter, r *http.Request) (entries.Filter, bool) {
	f, ok := entryFilter(w, r)
	if !ok {
		return f, false
	}
	switch f.State {
	case "":
		f.State = entries.StateUnprocessed
	case entries.StateNonBillable:
		badQuery(w)
		return f, false
	}
	return f, true
}

func (h *handlers) getBilling(w http.ResponseWriter, r *http.Request) {
	f, ok := billingFilter(w, r)
	if !ok {
		return
	}
	out, err := h.Entries.Billing(r.Context(), organization.FromContext(r.Context()).ID, access(r), f)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) getSelection(w http.ResponseWriter, r *http.Request) {
	f, ok := billingFilter(w, r)
	if !ok {
		return
	}
	out, err := h.Entries.Selection(r.Context(), organization.FromContext(r.Context()).ID, f)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *handlers) processEntries(w http.ResponseWriter, r *http.Request) {
	h.changeProcessed(w, r, "billing.process", h.Entries.Process)
}

func (h *handlers) reopenEntries(w http.ResponseWriter, r *http.Request) {
	h.changeProcessed(w, r, "billing.reopen", h.Entries.Reopen)
}

type processFunc func(context.Context, string, catalog.Actor, []entries.SelectionItem, *entries.Idempotency) (entries.ProcessResult, *entries.Stored, error)

// changeProcessed answers a process or reopen. Both need an idempotency key,
// also from a session.
func (h *handlers) changeProcessed(w http.ResponseWriter, r *http.Request, operation string, change processFunc) {
	org, actor, ok := h.writable(w, r)
	if !ok {
		return
	}
	raw, ok := readBody(w, r, maxBillingBodyBytes)
	if !ok {
		return
	}
	var in struct {
		Items []entries.SelectionItem `json:"items"`
	}
	if !decodeJSONLimit(w, r, &in, maxBillingBodyBytes) {
		return
	}
	idem, ok := idempotencyOf(w, r, org.ID, operation, raw)
	if !ok {
		return
	}
	if idem == nil {
		WriteError(w, http.StatusBadRequest, "idempotency_key_required", "Idempotency-Key is required for this request.", nil)
		return
	}
	idem.Status = http.StatusOK
	if fields := itemErrors(in.Items); fields != nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", msgValidation, fields)
		return
	}
	out, stored, err := change(r.Context(), org.ID, actor, in.Items, idem)
	if err != nil {
		h.entriesError(w, r, err)
		return
	}
	writeCreated(w, out, stored)
}

// itemErrors names every malformed value. The service checks the number of
// items and repeats, so an oversized batch is not read here.
func itemErrors(items []entries.SelectionItem) []FieldError {
	if len(items) > entries.MaxBatch {
		return nil
	}
	var out []FieldError
	for i, item := range items {
		invalid := func(name string) {
			out = append(out, FieldError{Field: "items[" + strconv.Itoa(i) + "]." + name, Code: "invalid"})
		}
		if item.Kind != entries.KindTime && item.Kind != entries.KindMileage {
			invalid("kind")
		}
		if !ids.Valid(item.ID) {
			invalid("id")
		}
		if item.Version < 1 {
			invalid("version")
		}
	}
	return out
}

// writeStale answers a selection that cannot be changed. Its envelope lists
// the problem items, which WriteError cannot carry.
func writeStale(w http.ResponseWriter, stale *entries.StaleError) {
	var body struct {
		Error struct {
			Code    string            `json:"code"`
			Message string            `json:"message"`
			Items   []entries.Problem `json:"items"`
		} `json:"error"`
	}
	body.Error.Code = "selection_stale"
	body.Error.Message = "Some entries changed or cannot be processed. Reload the selection."
	body.Error.Items = stale.Problems
	writeJSON(w, http.StatusConflict, body)
}
