package api

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

// rule says which API tokens may use a route. Sessions are not affected.
type rule int

const (
	ruleAny          rule = iota // session or any token
	ruleSession                  // tokens forbidden
	ruleReports                  // tokens need agent-reports
	ruleEntriesRead              // any token; the handler builds entries.Access
	ruleEntriesWrite             // any token; the actor carries the token; creates need a key
)

// route registers a handler together with its token rule. Every API route is
// registered through it, so none can be served without a rule.
func (h *handlers) route(r chi.Router, method, pattern string, rl rule, handler http.HandlerFunc) {
	h.rules[method+" "+pattern] = rl
	r.With(h.allow(rl)).Method(method, pattern, handler)
}

// allow enforces rl. A rule it does not know is as strict as ruleSession.
func (h *handlers) allow(rl rule) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, authenticated := auth.PrincipalFrom(r.Context())
			var refused bool
			switch rl {
			case ruleAny, ruleEntriesRead, ruleEntriesWrite:
			case ruleReports:
				refused = p.IsToken() && p.Preset != tokens.PresetReports
			default:
				// A public route has no principal: refuse the header itself.
				_, header := r.Header["Authorization"]
				refused = p.IsToken() || (!authenticated && header)
			}
			if refused {
				forbidden(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
