// Command timekeepr runs the TimeKeepr server.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Usage:
  timekeepr serve                       run the server (configured by TIMEKEEPR_* environment variables)
  timekeepr healthcheck [--url URL]     exit 0 when URL (default http://127.0.0.1:8080/healthz) answers 200
  timekeepr version                     print the version
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Environ(), os.Stdout, os.Stderr))
}

// run executes a command and returns its exit code: 0 on success, 1 on a
// runtime failure, 2 on a usage error.
func run(ctx context.Context, args, environ []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "serve":
		return serve(ctx, environ, stderr)
	case "healthcheck":
		return healthcheck(ctx, args[1:], stderr)
	case "version":
		fmt.Fprintln(stdout, version)
		return 0
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
}
