// Package server wires TimeKeepr's HTTP surface: health probes, the JSON API,
// the MCP endpoint, the single-page app, security headers, request logging and shutdown.
package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/bart-sysf/timekeepr/internal/api"
	"github.com/bart-sysf/timekeepr/internal/mcpserver"
	"github.com/bart-sysf/timekeepr/internal/webassets"
)

// shutdownTimeout is how long shutdown waits for in-flight requests; a variable so tests can shorten it.
var shutdownTimeout = 15 * time.Second

const (
	pingTimeout = 2 * time.Second

	contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
		"font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"
)

// Database is what the server needs from the database: a ping for readiness
// and a close at the end of shutdown (which also releases the instance lock).
type Database interface {
	Ping(ctx context.Context) error
	Close() error
}

// Deps are the server's collaborators.
type Deps struct {
	Version string
	DB      Database
	Dist    fs.FS // the web build; defaults to the embedded one
	Logger  *slog.Logger
	// API holds the services and settings of /api/v1; Version and Logger are filled in here.
	API api.Deps
	// MCP holds the services and settings of /mcp; Version and Logger are filled in here.
	MCP mcpserver.Deps
}

// Server is the HTTP server.
type Server struct {
	deps    Deps
	handler http.Handler
	ready   atomic.Bool
}

// New builds the server. Call it after migrations are applied: it starts ready.
func New(deps Deps) *Server { return newServer(deps, nil) }

func newServer(deps Deps, extra func(chi.Router)) *Server {
	if deps.Dist == nil {
		deps.Dist = webassets.Dist()
	}
	deps.API.Version = deps.Version
	if deps.API.Logger == nil {
		deps.API.Logger = deps.Logger
	}
	deps.MCP.Version = deps.Version
	if deps.MCP.Logger == nil {
		deps.MCP.Logger = deps.Logger
	}
	s := &Server{deps: deps}
	s.ready.Store(true)

	r := chi.NewRouter()
	r.Use(requestID, s.requestLog, securityHeaders, s.recoverer)
	r.Get("/healthz", s.healthz)
	r.Head("/healthz", s.healthz)
	r.Get("/readyz", s.readyz)
	r.Head("/readyz", s.readyz)
	r.Mount("/api/v1", api.Router(deps.API))
	r.Handle("/mcp", mcpserver.Handler(deps.MCP))
	for _, pattern := range []string{"/api", "/api/*", "/mcp/*"} {
		r.HandleFunc(pattern, api.NotFound)
	}
	if extra != nil {
		extra(r)
	}
	spa := webassets.Handler(deps.Dist)
	r.NotFound(spa.ServeHTTP)
	r.MethodNotAllowed(spa.ServeHTTP)
	s.handler = r
	return s
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler { return s.handler }

func (s *Server) httpServer() *http.Server {
	return &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
}

// Run serves on ln until ctx is cancelled, then marks the server not ready,
// stops accepting connections, waits up to 15 seconds for in-flight requests
// and closes the database.
func (s *Server) Run(ctx context.Context, ln net.Listener) error {
	srv := s.httpServer()
	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.Serve(ln) }()

	var err error
	select {
	case err = <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
	case <-ctx.Done():
		s.ready.Store(false)
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		err = srv.Shutdown(shutdownCtx)
		cancel()
		if errors.Is(err, context.DeadlineExceeded) {
			// Requests still running after the wait are cut off; that is still a clean exit.
			s.deps.Logger.Warn("shutdown timed out; closing remaining connections")
			_ = srv.Close()
			err = nil
		}
		<-serveErr
	}
	s.ready.Store(false)
	s.deps.Logger.Info("shutdown")
	if cerr := s.deps.DB.Close(); cerr != nil && err == nil {
		err = fmt.Errorf("close database: %w", cerr)
	}
	return err
}

// requestID gives every request a server-generated id. It ignores any
// X-Request-Id header, so client-chosen text never reaches the logs.
func requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var raw [8]byte
		_, _ = rand.Read(raw[:])
		ctx := context.WithValue(r.Context(), middleware.RequestIDKey, hex.EncodeToString(raw[:]))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func isJSONPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/") || path == "/mcp" || strings.HasPrefix(path, "/mcp/")
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// requestLog logs each request once with method, path (no query string),
// status, duration and request id. It never logs headers, cookies or bodies.
func (s *Server) requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		level := slog.LevelInfo
		if r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
			level = slog.LevelDebug
		}
		s.deps.Logger.Log(r.Context(), level, "request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", status,
			"duration_ms", float64(time.Since(start).Microseconds())/1000,
			"request_id", middleware.GetReqID(r.Context()),
		)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if v == http.ErrAbortHandler {
				panic(v)
			}
			s.deps.Logger.Error("panic", "panic", fmt.Sprint(v), "method", r.Method, "path", r.URL.Path,
				"request_id", middleware.GetReqID(r.Context()))
			if isJSONPath(r.URL.Path) {
				api.Internal(w)
				return
			}
			http.Error(w, "internal server error", http.StatusInternalServerError)
		}()
		next.ServeHTTP(w, r)
	})
}
