// Package mcpserver serves the Model Context Protocol endpoint: stateless
// Streamable HTTP, authenticated by an API token on every request. The tools
// call the same services, with the same membership and preset checks, as the
// REST API.
package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bart-sysf/timekeepr/internal/api"
	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

const (
	maxBodyBytes = 64 << 10
	principalKey = "principal"
)

// Deps are the services and settings of the endpoint.
type Deps struct {
	Tokens  *tokens.Service
	Orgs    *organization.Service
	Catalog *catalog.Service
	Entries *entries.Service
	// ExternalOrigin is empty in development.
	ExternalOrigin, Version string
	// Trusted are the proxies whose X-Forwarded-For names the client.
	Trusted []netip.Prefix
	Logger  *slog.Logger
}

// Handler serves /mcp. A request passes the host, origin, cookie, failed
// attempt, token and request limit checks, in that order, before the protocol
// sees it.
func Handler(d Deps) http.Handler {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	if d.Version == "" {
		d.Version = "dev"
	}
	server := d.newServer()
	protocol := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:           true,
		JSONResponse:        true,
		MaxRequestBodyBytes: maxBodyBytes,
		// Replaced by checkHost, which also works behind a host-local proxy.
		DisableLocalhostProtection: true,
		Logger:                     d.Logger,
	})
	// Expiry is enforced by tokens.Authenticate with its own clock.
	authenticated := sdkauth.RequireBearerToken(d.verify, &sdkauth.RequireBearerTokenOptions{AllowMissingExpiration: true})(d.limitToken(singleMessage(protocol)))
	return d.checkHost(d.checkOrigin(refuseCookie(d.blockFailures(authenticated))))
}

func (d Deps) newServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "timekeepr", Title: "TimeKeepr", Version: d.Version},
		&mcp.ServerOptions{Instructions: instructions})
	d.addCatalogTools(server)
	d.addEntryTools(server)
	d.addReportTools(server)
	return server
}

// checkHost accepts the external origin's host, or a loopback name when there
// is no external origin, so that no other name reaches the endpoint.
func (d Deps) checkHost(next http.Handler) http.Handler {
	allowed := []string{"localhost", "127.0.0.1", "::1"}
	if d.ExternalOrigin != "" {
		allowed = nil
		// An unparsable origin allows no host.
		if u, err := url.Parse(d.ExternalOrigin); err == nil && u.Hostname() != "" {
			allowed = []string{u.Hostname()}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := (&url.URL{Host: r.Host}).Hostname()
		for _, name := range allowed {
			if strings.EqualFold(host, name) {
				next.ServeHTTP(w, r)
				return
			}
		}
		api.WriteError(w, http.StatusForbidden, "forbidden_host", "Host not allowed.", nil)
	})
}

// checkOrigin is the REST cross-origin check. Only POST reaches the protocol.
func (d Deps) checkOrigin(next http.Handler) http.Handler {
	allowed := api.CrossOriginCheck(d.ExternalOrigin, d.Logger)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && !allowed(r) {
			api.WriteError(w, http.StatusForbidden, "cross_origin", api.MsgCrossOrigin, nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// refuseCookie refuses a request that carries both a session and a token.
func refuseCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, header := r.Header["Authorization"]; header && api.HasSessionCookie(r) {
			api.WriteError(w, http.StatusBadRequest, "invalid_request", api.MsgBothAuth, nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (d Deps) clientKey(r *http.Request) string { return auth.ClientKey(r, d.Trusted) }

// blockFailures refuses a bearer token from an address with too many rejected
// ones, before the token is checked. The scheme is read as the SDK reads it.
func (d Deps) blockFailures(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if values := r.Header.Values("Authorization"); len(values) == 1 {
			if fields := strings.Fields(values[0]); len(fields) > 0 && strings.EqualFold(fields[0], "Bearer") {
				if blocked, retry := d.Tokens.FailureBlocked(d.clientKey(r)); blocked {
					tooMany(w, retry, "too many failed token attempts")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// limitToken counts each authenticated request against its token and limits
// how many run at the same time. It runs after the SDK's check, because verify
// cannot answer 429.
func (d Deps) limitToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		info := sdkauth.TokenInfoFromContext(r.Context())
		if info == nil {
			// Unreachable behind RequireBearerToken; refuse rather than skip.
			http.Error(w, "unauthenticated", http.StatusUnauthorized)
			return
		}
		if ok, retry := d.Tokens.AllowRequest(info.UserID); !ok {
			tooMany(w, retry, "too many requests")
			return
		}
		release, ok := d.Tokens.Acquire(info.UserID)
		if !ok {
			tooMany(w, time.Second, "too many concurrent requests")
			return
		}
		defer release()
		next.ServeHTTP(w, r)
	})
}

// singleMessage refuses a list of messages: the answers of a list are all held
// in memory together. The SDK refuses lists only for newer protocol versions.
func singleMessage(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
		var tooLarge *http.MaxBytesError
		switch {
		case errors.As(err, &tooLarge):
			http.Error(w, fmt.Sprintf("request body exceeds %d bytes", maxBodyBytes), http.StatusRequestEntityTooLarge)
		case err != nil:
			http.Error(w, "cannot read request body", http.StatusBadRequest)
		case isBatch(body):
			http.Error(w, "batch requests are not supported; send one message per request", http.StatusBadRequest)
		default:
			r.Body = io.NopCloser(bytes.NewReader(body))
			next.ServeHTTP(w, r)
		}
	})
}

// isBatch reports whether body is a JSON array. White space is what JSON allows.
func isBatch(body []byte) bool {
	rest := bytes.TrimLeft(body, " \t\r\n")
	return len(rest) > 0 && rest[0] == '['
}

// tooMany answers 429 in the plain-text style of the SDK's 401.
func tooMany(w http.ResponseWriter, retry time.Duration, message string) {
	w.Header().Set("Retry-After", api.RetryAfter(retry))
	http.Error(w, message, http.StatusTooManyRequests)
}

// verify authenticates the token. The SDK writes the returned error into the
// response, so an unexpected cause only goes to the log.
func (d Deps) verify(ctx context.Context, token string, r *http.Request) (*sdkauth.TokenInfo, error) {
	if len(r.Header.Values("Authorization")) != 1 {
		return nil, sdkauth.ErrInvalidToken
	}
	p, err := d.Tokens.Authenticate(ctx, token)
	switch {
	case errors.Is(err, auth.ErrUnauthenticated):
		d.Tokens.RecordFailure(d.clientKey(r))
		return nil, fmt.Errorf("token: %w", sdkauth.ErrInvalidToken)
	case err != nil:
		d.Logger.Error("mcp authentication", "error", err)
		return nil, errors.New("internal error")
	}
	return &sdkauth.TokenInfo{UserID: p.TokenID, Extra: map[string]any{principalKey: p}}, nil
}

// call is the authenticated context of one tool call.
type call struct {
	p     auth.Principal
	org   organization.Org
	actor catalog.Actor
	acc   entries.Access
}

func (c call) entryOrg() entries.Org { return entries.Org{ID: c.org.ID, Timezone: c.org.Timezone} }

// begin reads the caller of a tool call and checks the live membership. It
// fails closed: without a token principal no tool runs.
func (d Deps) begin(ctx context.Context, req *mcp.CallToolRequest) (call, error) {
	if req.Extra == nil || req.Extra.TokenInfo == nil {
		return call{}, errors.New("mcp: tool call without token information")
	}
	p, ok := req.Extra.TokenInfo.Extra[principalKey].(auth.Principal)
	if !ok || !p.IsToken() {
		return call{}, errors.New("mcp: tool call without a token principal")
	}
	org, err := d.Orgs.GetForMember(ctx, p.TokenOrgID, p.UserID)
	if err != nil {
		return call{}, err
	}
	reports := p.Preset == tokens.PresetReports
	c := call{p: p, org: org, actor: catalog.Actor{UserID: p.UserID, Source: audit.SourceMCP, TokenID: p.TokenID, ReadAll: reports}}
	if !reports {
		c.acc = entries.Access{OwnerID: p.UserID}
	}
	return c, nil
}

// kind says whether a tool changes data.
type kind bool

const (
	reads  kind = false
	writes kind = true
)

func annotations(k kind) *mcp.ToolAnnotations {
	closed, destructive := false, false
	if k == reads {
		return &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &closed}
	}
	return &mcp.ToolAnnotations{DestructiveHint: &destructive, OpenWorldHint: &closed}
}

// addTool registers one tool: it authorizes the call, refuses writes to an
// archived organization and turns errors into the REST envelope.
func addTool[In, Out any](d Deps, s *mcp.Server, name, description string, k kind, run func(context.Context, call, In) (Out, error)) {
	tool := &mcp.Tool{Name: name, Description: description, InputSchema: inputSchema[In](), Annotations: annotations(k)}
	mcp.AddTool(s, tool, func(ctx context.Context, req *mcp.CallToolRequest, in In) (res *mcp.CallToolResult, out Out, _ error) {
		var zero Out
		// The SDK runs handlers on its own goroutines, outside the server's
		// recoverer: a panic here would end the process.
		defer func() {
			if v := recover(); v != nil {
				res, out = toolError(d.Logger, name, fmt.Errorf("panic: %v", v)), zero
			}
		}()
		c, err := d.begin(ctx, req)
		if err == nil && k == writes && c.org.Archived {
			err = errArchived
		}
		if err == nil {
			out, err = run(ctx, c, in)
		}
		if err != nil {
			return toolError(d.Logger, name, err), zero, nil
		}
		return nil, out, nil
	})
}
