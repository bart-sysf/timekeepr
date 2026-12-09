package api

import (
	"encoding/json"
	"net/http"

	"github.com/bart-sysf/timekeepr/internal/auth"
)

func (h *handlers) me(w http.ResponseWriter, r *http.Request) {
	me, err := h.Auth.Me(r.Context(), principal(r).UserID)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, me)
}

func (h *handlers) getPreferences(w http.ResponseWriter, r *http.Request) {
	p, err := h.Auth.Preferences(r.Context(), principal(r).UserID)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// optionalString tells an omitted field from null and from a value.
type optionalString struct {
	set     bool
	value   *string
	invalid bool
}

func (o *optionalString) UnmarshalJSON(b []byte) error {
	o.set = true
	if string(b) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		o.invalid = true
		return nil
	}
	o.value = &s
	return nil
}

func (o optionalString) patch(valid func(string) bool) (auth.Optional, bool) {
	if o.invalid || (o.value != nil && !valid(*o.value)) {
		return auth.Optional{}, false
	}
	return auth.Optional{Set: o.set, Value: o.value}, true
}

func (h *handlers) patchPreferences(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Language optionalString `json:"language"`
		Theme    optionalString `json:"theme"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	var patch auth.PreferencesPatch
	var fields []FieldError
	var ok bool
	if patch.Language, ok = in.Language.patch(auth.ValidLanguage); !ok {
		fields = append(fields, FieldError{Field: "language", Code: "invalid"})
	}
	if patch.Theme, ok = in.Theme.patch(auth.ValidTheme); !ok {
		fields = append(fields, FieldError{Field: "theme", Code: "invalid"})
	}
	if fields != nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", msgValidation, fields)
		return
	}
	p, err := h.Auth.UpdatePreferences(r.Context(), principal(r).UserID, patch)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
