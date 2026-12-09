package api

import (
	"encoding/json"
	"net/http"
)

// FieldError names one invalid field in a request.
type FieldError struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

type errorBody struct {
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Fields  []FieldError `json:"fields,omitempty"`
}

// WriteError writes {"error":{"code":…,"message":…,"fields":[…]}} with
// Content-Type application/json and Cache-Control no-store.
func WriteError(w http.ResponseWriter, status int, code, message string, fields []FieldError) {
	writeJSON(w, status, struct {
		Error errorBody `json:"error"`
	}{errorBody{Code: code, Message: message, Fields: fields}})
}

// NotFound writes the 404 envelope.
func NotFound(w http.ResponseWriter, _ *http.Request) {
	WriteError(w, http.StatusNotFound, "not_found", "Not found.", nil)
}

// MethodNotAllowed writes the 405 envelope.
func MethodNotAllowed(w http.ResponseWriter, _ *http.Request) {
	WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.", nil)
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
