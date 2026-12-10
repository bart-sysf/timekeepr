package api

import (
	"errors"
	"mime"
	"net/http"
	"strings"

	"github.com/bart-sysf/timekeepr/internal/auth"
)

const (
	maxBodyBytes  = 64 << 10
	cookieName    = "timekeepr_session"
	msgUnauth     = "Authentication required."
	msgBothAuth   = "Send either a session cookie or a bearer token, not both."
	msgCrossOrig  = "Cross-origin request rejected."
	msgNeedJSON   = "Content-Type must be application/json."
	msgTooLarge   = "Request body too large."
	msgValidation = "Validation failed."
)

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

// requireAuth authenticates a bearer token or else the session cookie and
// stores the principal; any failure to authenticate is a 401. A request that
// carries both is refused.
func (h *handlers) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p auth.Principal
		err := errUnauth
		if values, present := r.Header["Authorization"]; present {
			if hasSessionCookie(r) {
				WriteError(w, http.StatusBadRequest, "invalid_request", msgBothAuth, nil)
				return
			}
			if secret, ok := bearerSecret(values); ok && h.Tokens != nil {
				p, err = h.Tokens.Authenticate(r.Context(), secret)
			}
		} else if c, cerr := r.Cookie(cookieName); cerr == nil {
			p, err = h.Auth.Authenticate(r.Context(), c.Value)
		}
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

// bearerSecret reads the one "Bearer <secret>" Authorization header. The
// scheme compares without case (RFC 6750).
func bearerSecret(values []string) (string, bool) {
	if len(values) != 1 {
		return "", false
	}
	scheme, secret, found := strings.Cut(values[0], " ")
	return secret, found && strings.EqualFold(scheme, "Bearer")
}

// hasSessionCookie reports whether a session cookie was sent at all, also one
// whose value net/http would drop as malformed.
func hasSessionCookie(r *http.Request) bool {
	for _, line := range r.Header.Values("Cookie") {
		for part := range strings.SplitSeq(line, ";") {
			if name, _, _ := strings.Cut(strings.TrimSpace(part), "="); name == cookieName {
				return true
			}
		}
	}
	return false
}

func (h *handlers) internalError(w http.ResponseWriter, r *http.Request, err error) {
	h.log.Error("api error", "error", err, "method", r.Method, "path", r.URL.Path)
	Internal(w)
}
