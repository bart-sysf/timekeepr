package api

import (
	"errors"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bart-sysf/timekeepr/internal/auth"
)

const (
	maxBodyBytes   = 64 << 10
	cookieName     = "timekeepr_session"
	msgUnauth      = "Authentication required."
	MsgBothAuth    = "Send either a session cookie or a bearer token, not both."
	MsgCrossOrigin = "Cross-origin request rejected."
	msgNeedJSON    = "Content-Type must be application/json."
	msgTooLarge    = "Request body too large."
	msgValidation  = "Validation failed."

	msgTokenFailures = "Too many failed token attempts. Try again later."
	msgTokenRequests = "Too many requests with this token. Try again later."

	msgTokenConcurrent = "Too many requests at the same time with this token. Try again later."
	msgLargeReads      = "Too many reports or exports at the same time. Try again later."
	largeReadRetry     = 10 * time.Second
)

func unsafeMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// CrossOriginCheck returns a test that reports whether a request that changes
// data may come from where it says: fetch-metadata/Origin protection and an
// exact match with the external origin.
func CrossOriginCheck(externalOrigin string, log *slog.Logger) func(*http.Request) bool {
	protection := http.NewCrossOriginProtection()
	if externalOrigin != "" {
		// The origin is validated and normalized by config.Load.
		if err := protection.AddTrustedOrigin(externalOrigin); err != nil {
			log.Error("trusted origin rejected", "error", err)
		}
	}
	return func(r *http.Request) bool {
		if protection.Check(r) != nil {
			return false
		}
		origin := r.Header.Get("Origin")
		return origin == "" || externalOrigin == "" || origin == externalOrigin
	}
}

// originChecks protects unsafe methods: the cross-origin check and JSON
// bodies only.
func (h *handlers) originChecks(next http.Handler) http.Handler {
	allowed := CrossOriginCheck(h.ExternalOrigin, h.log)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !unsafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}
		if !allowed(r) {
			WriteError(w, http.StatusForbidden, "cross_origin", MsgCrossOrigin, nil)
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
// carries both is refused. Token requests are rate limited.
func (h *handlers) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p auth.Principal
		err := errUnauth
		if values, present := r.Header["Authorization"]; present {
			if HasSessionCookie(r) {
				WriteError(w, http.StatusBadRequest, "invalid_request", MsgBothAuth, nil)
				return
			}
			if secret, ok := bearerSecret(values); ok && h.Tokens != nil {
				ip := auth.ClientKey(r, h.Trusted)
				if blocked, retry := h.Tokens.FailureBlocked(ip); blocked {
					writeRateLimited(w, retry, msgTokenFailures)
					return
				}
				p, err = h.Tokens.Authenticate(r.Context(), secret)
				if errors.Is(err, errUnauth) {
					h.Tokens.RecordFailure(ip)
				} else if err == nil {
					if ok, retry := h.Tokens.AllowRequest(p.TokenID); !ok {
						writeRateLimited(w, retry, msgTokenRequests)
						return
					}
					release, ok := h.Tokens.Acquire(p.TokenID)
					if !ok {
						writeRateLimited(w, time.Second, msgTokenConcurrent)
						return
					}
					// Also runs after a crash in the handler.
					defer release()
				}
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

// writeRateLimited answers 429 with the wait in whole seconds, rounded up.
func writeRateLimited(w http.ResponseWriter, retry time.Duration, message string) {
	w.Header().Set("Retry-After", RetryAfter(retry))
	WriteError(w, http.StatusTooManyRequests, "rate_limited", message, nil)
}

// RetryAfter is the Retry-After header value for a wait.
func RetryAfter(wait time.Duration) string {
	return strconv.Itoa(int(math.Ceil(wait.Seconds())))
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

// HasSessionCookie reports whether a session cookie was sent at all, also one
// whose value net/http would drop as malformed.
func HasSessionCookie(r *http.Request) bool {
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
