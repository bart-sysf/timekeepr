package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// decodeJSON is decodeJSONLimit with the usual limit of 64 KiB.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	return decodeJSONLimit(w, r, dst, maxBodyBytes)
}

// decodeJSONLimit reads one JSON object of at most limit bytes into dst,
// rejecting unknown fields. It writes the error response and returns false on
// failure.
func decodeJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	err := dec.Decode(dst)
	if err == nil {
		// Exactly one value: anything but EOF afterwards is trailing data.
		if _, err2 := dec.Token(); !errors.Is(err2, io.EOF) {
			err = errors.New("trailing data")
		}
	}
	if err == nil {
		return true
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		WriteError(w, http.StatusRequestEntityTooLarge, "request_too_large", msgTooLarge, nil)
		return false
	}
	WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body.", nil)
	return false
}
