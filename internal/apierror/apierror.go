// Package apierror writes the JSON error envelope shared by every API package.
package apierror

import (
	"encoding/json"
	"net/http"
)

// Field names one invalid field in a request.
type Field struct {
	Field string `json:"field"`
	Code  string `json:"code"`
}

// Body describes one error.
type Body struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Fields  []Field `json:"fields,omitempty"`
}

// Envelope is {"error":{"code":…,"message":…,"fields":[…]}}.
type Envelope struct {
	Error Body `json:"error"`
}

// Write writes {"error":{"code":…,"message":…,"fields":[…]}} with
// Content-Type application/json and Cache-Control no-store.
func Write(w http.ResponseWriter, status int, code, message string, fields []Field) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope{Body{Code: code, Message: message, Fields: fields}})
}
