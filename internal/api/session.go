package api

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/bart-sysf/timekeepr/internal/auth"
)

var errUnauth = auth.ErrUnauthenticated

type handlers struct {
	Deps
	log   *slog.Logger
	rules map[string]rule // by method and pattern
}

func withPrincipal(ctx context.Context, p auth.Principal) context.Context {
	return auth.WithPrincipal(ctx, p)
}

func principal(r *http.Request) auth.Principal {
	p, _ := auth.PrincipalFrom(r.Context())
	return p
}

func (h *handlers) secureCookie() bool { return strings.HasPrefix(h.ExternalOrigin, "https://") }

func (h *handlers) sessionCookie(token string, maxAgeSeconds int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: h.secureCookie(), MaxAge: maxAgeSeconds}
}
