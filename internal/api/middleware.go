package api

import (
	"errors"
	"mime"
	"net/http"
)

const (
	maxBodyBytes  = 64 << 10
	cookieName    = "timekeepr_session"
	msgUnauth     = "Authentication required."
	msgCrossOrig  = "Cross-origin request rejected."
	msgNeedJSON   = "Content-Type must be application/json."
	msgTooLarge   = "Request body too large."
	msgValidation = "Validation failed."
)

// rejectAuthorization refuses any request that carries an Authorization
// header: M1 has no bearer authentication.
func rejectAuthorization(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, present := r.Header["Authorization"]; present {
			WriteError(w, http.StatusUnauthorized, "unauthenticated", "API tokens are not supported yet.", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func unsafeMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// originChecks protects unsafe methods: fetch-metadata/Origin protection, an
// exact match with the external origin, and JSON bodies only.
func (h *handlers) originChecks(next http.Handler) http.Handler {
	protection := http.NewCrossOriginProtection()
	if h.ExternalOrigin != "" {
		// The origin is validated and normalized by config.Load.
		if err := protection.AddTrustedOrigin(h.ExternalOrigin); err != nil {
			h.log.Error("trusted origin rejected", "error", err)
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !unsafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		if err := protection.Check(r); err != nil {
			WriteError(w, http.StatusForbidden, "cross_origin", msgCrossOrig, nil)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && h.ExternalOrigin != "" && origin != h.ExternalOrigin {
			WriteError(w, http.StatusForbidden, "cross_origin", msgCrossOrig, nil)
			return
		}
		if r.ContentLength != 0 {
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if err != nil || mt != "application/json" {
				WriteError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", msgNeedJSON, nil)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// requireSession authenticates the session cookie and stores the principal;
// any failure to authenticate is a 401.
func (h *handlers) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "unauthenticated", msgUnauth, nil)
			return
		}
		p, err := h.Auth.Authenticate(r.Context(), c.Value)
		switch {
		case errors.Is(err, errUnauth):
			WriteError(w, http.StatusUnauthorized, "unauthenticated", msgUnauth, nil)
		case err != nil:
			h.internalError(w, r, err)
		default:
			next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), p)))
		}
	})
}

func (h *handlers) internalError(w http.ResponseWriter, r *http.Request, err error) {
	h.log.Error("api error", "error", err, "method", r.Method, "path", r.URL.Path)
	Internal(w)
}
