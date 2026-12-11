package api

import (
	"encoding/json"
	"net/http"

	"github.com/bart-sysf/timekeepr/internal/apierror"
)

// FieldError names one invalid field in a request.
type FieldError = apierror.Field

// WriteError writes {"error":{"code":…,"message":…,"fields":[…]}} with
// Content-Type application/json and Cache-Control no-store.
func WriteError(w http.ResponseWriter, status int, code, message string, fields []FieldError) {
	apierror.Write(w, status, code, message, fields)
}

// NotFound writes the 404 envelope.
func NotFound(w http.ResponseWriter, _ *http.Request) {
	WriteError(w, http.StatusNotFound, "not_found", "Not found.", nil)
}

// routeNotFound is the router's own 404. The header is a test aid that tells it
// apart from a handler's 404; it says no more than "no such route".
func routeNotFound(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Timekeepr-Route", "none")
	NotFound(w, r)
}

// MethodNotAllowed writes the 405 envelope.
func MethodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.", nil)
}

const msgForbidden = "This token's preset does not allow this request."

// forbidden answers a token request its preset does not allow.
func forbidden(w http.ResponseWriter) {
	WriteError(w, http.StatusForbidden, "forbidden", msgForbidden, nil)
}

// Internal writes the 500 envelope.
func Internal(w http.ResponseWriter) {
	WriteError(w, http.StatusInternalServerError, "internal", "Internal server error.", nil)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
