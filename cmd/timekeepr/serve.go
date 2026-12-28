package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"github.com/bart-sysf/timekeepr/internal/api"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/backup"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/config"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/entries"
	"github.com/bart-sysf/timekeepr/internal/logging"
	"github.com/bart-sysf/timekeepr/internal/mcpserver"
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
	db, err := database.Open(ctx, cfg.DataDir, database.BeforeUpgrade(preUpgradeBackup(cfg.PreUpgradeBackupDir(), time.Now,
		func(path string, info backup.Info, from, to int64) {
			log.Info("pre-upgrade backup written", "path", path, "from_schema", from, "to_schema", to,
				"bytes", info.Bytes, "sha256", info.SHA256)
		})))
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
	// The server has no TLS, so an https origin always means a proxy.
	if strings.HasPrefix(cfg.ExternalOrigin, "https://") && len(cfg.TrustedProxies) == 0 {
		log.Warn("no trusted proxies configured: all clients behind a proxy share one login limit",
			"setting", "TIMEKEEPR_TRUSTED_PROXIES")
	}
	// REST and MCP share the services, so both apply the same rules.
	orgs, cat := &organization.Service{DB: db}, &catalog.Service{DB: db}
	ent, toks := &entries.Service{DB: db}, &tokens.Service{DB: db}
	srv := server.New(server.Deps{Version: version, DB: db, Logger: log,
		API: api.Deps{
			Auth:           auth.NewService(db, cfg.SessionMaxAge, cfg.SessionIdleTimeout),
			Orgs:           orgs,
			Catalog:        cat,
			Entries:        ent,
			Tokens:         toks,
			ExternalOrigin: cfg.ExternalOrigin,
			Dev:            cfg.Dev,
			Trusted:        cfg.TrustedProxies,
		},
		MCP: mcpserver.Deps{Tokens: toks, Orgs: orgs, Catalog: cat, Entries: ent, ExternalOrigin: cfg.ExternalOrigin, Trusted: cfg.TrustedProxies},
	})
	if err := srv.Run(ctx, ln); err != nil && !errors.Is(err, context.Canceled) {
		log.Error("server failed", "error", err)
		return 1
	}
	return 0
}
