package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"

	"github.com/bart-sysf/timekeepr/internal/api"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/config"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/logging"
	"github.com/bart-sysf/timekeepr/internal/organization"
	"github.com/bart-sysf/timekeepr/internal/server"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

// serve runs the server until ctx is cancelled and returns the exit code.
func serve(ctx context.Context, environ []string, stderr io.Writer) int {
	cfg, err := config.Load(environ)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if err := cfg.CheckServe(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	log, err := logging.New(stderr, cfg.LogLevel, cfg.LogFormat)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	db, err := database.Open(ctx, cfg.DataDir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		_ = db.Close()
		fmt.Fprintf(stderr, "listen: %v\n", err)
		return 1
	}
	log.Info("starting", "version", version, "listen", ln.Addr().String(), "data_dir", cfg.DataDir)
	srv := server.New(server.Deps{Version: version, DB: db, Logger: log, API: api.Deps{
		Auth:           auth.NewService(db, cfg.SessionMaxAge, cfg.SessionIdleTimeout),
		Orgs:           &organization.Service{DB: db},
		Catalog:        &catalog.Service{DB: db},
		Entries:        &entries.Service{DB: db},
		Tokens:         &tokens.Service{DB: db},
		ExternalOrigin: cfg.ExternalOrigin,
		Dev:            cfg.Dev,
		Trusted:        cfg.TrustedProxies,
	}})
	if err := srv.Run(ctx, ln); err != nil && !errors.Is(err, context.Canceled) {
		log.Error("server failed", "error", err)
		return 1
	}
	return 0
}
