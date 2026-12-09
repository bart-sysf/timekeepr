package api

import (
	"errors"
	"math"
	"net/http"
	"strconv"

	"github.com/bart-sysf/timekeepr/internal/auth"
)

func (h *handlers) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	var fields []FieldError
	if in.Username == "" {
		fields = append(fields, FieldError{Field: "username", Code: "required"})
	}
	if in.Password == "" {
		fields = append(fields, FieldError{Field: "password", Code: "required"})
	}
	if fields != nil {
		WriteError(w, http.StatusUnprocessableEntity, "validation_failed", msgValidation, fields)
		return
	}
	presented := ""
	if c, err := r.Cookie(cookieName); err == nil {
		presented = c.Value
	}
	ip := auth.ClientIP(r, h.Trusted).String()
	token, me, _, err := h.Auth.Login(r.Context(), in.Username, in.Password, ip, presented)
	var limited auth.ErrRateLimited
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Incorrect username or password.", nil)
	case errors.As(err, &limited):
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(limited.RetryAfter.Seconds()))))
		WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many login attempts. Try again later.", nil)
	case err != nil:
		h.internalError(w, r, err)
	default:
		http.SetCookie(w, h.sessionCookie(token, int(h.Auth.MaxAge.Seconds())))
		writeJSON(w, http.StatusOK, me)
	}
}

func (h *handlers) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		if err := h.Auth.Logout(r.Context(), c.Value); err != nil {
			h.internalError(w, r, err)
			return
		}
	}
	http.SetCookie(w, h.sessionCookie("", -1))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
