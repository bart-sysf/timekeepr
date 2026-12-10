package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/bart-sysf/timekeepr/internal/admin"
	"github.com/bart-sysf/timekeepr/internal/backup"
	"github.com/bart-sysf/timekeepr/internal/config"
)

// isTerminal reports whether in is a terminal. Tests replace it.
var isTerminal = func(in io.Reader) bool {
	f, ok := in.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// ask prompts on the terminal and returns the typed line. Without a terminal it
// is a usage error naming the flag that answers in advance.
func (c *cli) ask(prompt, flagHint string) (string, error) {
	if !isTerminal(c.stdin) {
		return "", &usageError{msg: "stdin is not a terminal; use " + flagHint}
	}
	fmt.Fprint(c.stderr, prompt)
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(c.stdin).ReadString('\n')
		answer <- strings.TrimSpace(line)
	}()
	select {
	case line := <-answer:
		return line, nil
	case <-c.ctx.Done(): // Ctrl-C
		fmt.Fprintln(c.stderr)
		return "", context.Cause(c.ctx)
	}
}

func (c *cli) backupCreate(args []string) error {
	fs := flag.NewFlagSet("backup create", flag.ContinueOnError)
	output := fs.String("output", "", "")
	if _, err := parseArgs(fs, args, 0); err != nil {
		return err
	}
	if err := required(fs, "output"); err != nil {
		return err
	}
	if err := c.requireDatabase(); err != nil {
		return err
	}
	path, err := filepath.Abs(*output)
	if err != nil {
		return err
	}
	return c.with(func(svc *admin.Service) error {
		info, err := svc.Backup(c.ctx, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "backup written to %s (schema version %d, %s, sha256 %s)\n",
			path, info.SchemaVersion, info.Size(), info.SHA256)
		return nil
	})
}

// requireDatabase fails when there is nothing to back up, before opening the
// database would create an empty one.
func (c *cli) requireDatabase() error {
	cfg, err := config.Load(c.environ)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "timekeepr.db")); errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("no database in %s", cfg.DataDir)
	} else if err != nil {
		return err
	}
	return nil
}

// backupRestore never opens the current database through c.service, which
// would migrate it before it is set aside.
func (c *cli) backupRestore(args []string) error {
	fs := flag.NewFlagSet("backup restore", flag.ContinueOnError)
	input := fs.String("input", "", "")
	yes := fs.Bool("yes", false, "")
	if _, err := parseArgs(fs, args, 0); err != nil {
		return err
	}
	if err := required(fs, "input"); err != nil {
		return err
	}
	if *input == "-" && !*yes {
		return &usageError{msg: "--input - needs --yes"}
	}
	cfg, err := config.Load(c.environ)
	if err != nil {
		return err
	}
	var promptErr error
	res, err := backup.Restore(c.ctx, cfg.DataDir, *input, c.stdin, time.Now(), func(summary string) bool {
		fmt.Fprintln(c.stdout, summary)
		if *yes {
			return true
		}
		var answer string
		answer, promptErr = c.ask("Type restore to continue: ", "--yes")
		return promptErr == nil && answer == "restore"
	})
	if promptErr != nil {
		return promptErr
	}
	if err != nil {
		return err
	}
	previous := "no previous database"
	if res.Previous != "" {
		previous = "previous database kept as " + res.Previous
	}
	fmt.Fprintf(c.stdout, "restored %s; %s; %d sessions and %s revoked\n", res.Input, previous, res.SessionsRevoked, apiTokens(res.TokensRevoked))
	return nil
}

func (c *cli) orgDelete(args []string) error {
	fs := flag.NewFlagSet("org delete", flag.ContinueOnError)
	output := fs.String("backup", "", "")
	confirm := fs.String("confirm", "", "")
	got, err := parseArgs(fs, args, 1)
	if err != nil {
		return err
	}
	if err := required(fs, "backup"); err != nil {
		return err
	}
	slug := got[0]
	confirmed := false
	fs.Visit(func(f *flag.Flag) { confirmed = confirmed || f.Name == "confirm" })
	if confirmed && *confirm != slug {
		return &usageError{msg: "--confirm does not match " + slug}
	}
	path, err := filepath.Abs(*output)
	if err != nil {
		return err
	}
	return c.with(func(svc *admin.Service) error {
		plan, err := svc.OrgDeletePlan(c.ctx, slug)
		if err != nil {
			return err
		}
		if _, err := svc.BackupForDelete(c.ctx, plan, path); err != nil {
			return err
		}
		n := plan.Counts
		fmt.Fprintf(c.stdout, "Delete organization %s (%s): %d customers, %d projects, %d work types, %d routes, "+
			"%d time entries, %d mileage entries, %d memberships, %d API tokens, %d annual hours targets, %d audit events. Backup: %s.\n",
			slug, plan.Name, n["customers"], n["projects"], n["work_types"], n["routes"],
			n["time_entries"], n["mileage_entries"], n["memberships"], n["api_tokens"], n["annual_hours_targets"], n["audit_events"], path)
		if !confirmed {
			answer, err := c.ask("Type the organization slug to delete it: ", "--confirm "+slug)
			if err != nil {
				return err
			}
			if answer != slug {
				return errors.New("delete cancelled")
			}
		}
		if err := svc.DeleteOrg(c.ctx, plan, path); err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "deleted organization %s; backup kept at %s\n", slug, path)
		return nil
	})
}
