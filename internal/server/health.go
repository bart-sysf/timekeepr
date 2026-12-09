package server

import (
	"context"
	"encoding/json"
	"net/http"
)

func writeProbe(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// healthz answers 200 whenever the process serves HTTP.
func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	writeProbe(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz answers 200 when migrations are applied and the database answers
// within two seconds, 503 otherwise.
func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	type notReady struct {
		Ready  bool   `json:"ready"`
		Reason string `json:"reason"`
	}
	if !s.ready.Load() {
		writeProbe(w, http.StatusServiceUnavailable, notReady{false, "shutting down"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), pingTimeout)
	defer cancel()
	if err := s.deps.DB.Ping(ctx); err != nil {
		writeProbe(w, http.StatusServiceUnavailable, notReady{false, "database unavailable"})
		return
	}
	writeProbe(w, http.StatusOK, map[string]bool{"ready": true})
}
