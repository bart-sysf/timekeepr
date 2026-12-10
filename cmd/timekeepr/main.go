// Command timekeepr runs the TimeKeepr server.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // embeds the IANA timezone database
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

const usage = `Usage:
  timekeepr serve                       run the server (configured by TIMEKEEPR_* environment variables)
  timekeepr healthcheck [--url URL]     exit 0 when URL (default http://127.0.0.1:8080/healthz) answers 200
  timekeepr version                     print the version

Administration (reads TIMEKEEPR_DATA_DIR; --password-stdin takes the first line of stdin):
  timekeepr admin init --username U --display-name NAME [--password-stdin]
  timekeepr user create --username U --display-name NAME [--password-stdin]
  timekeepr user list
  timekeepr user set-password U [--password-stdin]
  timekeepr user disable U | enable U | delete U
  timekeepr org create --name NAME --slug S --timezone TZ
  timekeepr org list
  timekeepr org members S
  timekeepr org archive S | restore S
  timekeepr org add-user S U | remove-user S U
  timekeepr org delete S --backup FILE [--confirm S]
  timekeepr backup create --output FILE
  timekeepr backup restore --input FILE|- [--yes]
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Environ(), os.Stdin, os.Stdout, os.Stderr))
}

// run executes a command and returns its exit code: 0 on success, 1 on a
// runtime failure, 2 on a usage error.
func run(ctx context.Context, args, environ []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "serve":
		return serve(ctx, environ, stderr)
	case "healthcheck":
		return healthcheck(ctx, args[1:], stderr)
	case "admin", "user", "org", "backup":
		return runAdmin(ctx, args[0], args[1:], environ, stdin, stdout, stderr)
	case "version":
		fmt.Fprintln(stdout, version)
		return 0
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
}
