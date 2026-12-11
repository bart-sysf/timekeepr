package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"golang.org/x/term"

	"github.com/bart-sysf/timekeepr/internal/admin"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/backup"
	"github.com/bart-sysf/timekeepr/internal/config"
	"github.com/bart-sysf/timekeepr/internal/database"
)

// usageError is a command-line mistake: it exits 2 and shows the usage text.
type usageError struct {
	msg       string
	showUsage bool
}

func (e *usageError) Error() string { return e.msg }

func usageErr(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...), showUsage: true}
}

// cli is one administration command in progress.
type cli struct {
	ctx            context.Context
	environ        []string
	stdin          io.Reader
	stdout, stderr io.Writer
}

// runAdmin runs the admin, user, org and backup command groups.
func runAdmin(ctx context.Context, group string, args, environ []string, stdin io.Reader, stdout, stderr io.Writer) int {
	c := &cli{ctx: ctx, environ: environ, stdin: stdin, stdout: stdout, stderr: stderr}
	err := c.dispatch(group, args)
	var uerr *usageError
	switch {
	case err == nil:
		return 0
	case errors.As(err, &uerr):
		fmt.Fprintln(stderr, "timekeepr: "+uerr.msg)
		if uerr.showUsage {
			fmt.Fprint(stderr, usage)
		}
		return 2
	default:
		fmt.Fprintln(stderr, "timekeepr: "+err.Error())
		return 1
	}
}

// parseArgs parses flags and positionals in any order.
func parseArgs(fs *flag.FlagSet, args []string, wantPositionals int) ([]string, error) {
	fs.SetOutput(io.Discard)
	var positionals []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, usageErr("%s", err)
		}
		if fs.NArg() == 0 {
			break
		}
		positionals = append(positionals, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(positionals) < wantPositionals {
		return nil, usageErr("missing <%s>", positionalNames[fs.Name()][len(positionals)])
	}
	if len(positionals) > wantPositionals {
		return nil, usageErr("unexpected argument %s", positionals[wantPositionals])
	}
	return positionals, nil
}

var positionalNames = map[string][]string{
	"user set-password": {"username"}, "user disable": {"username"}, "user enable": {"username"}, "user delete": {"username"},
	"org members": {"slug"}, "org archive": {"slug"}, "org restore": {"slug"},
	"org add-user": {"slug", "username"}, "org remove-user": {"slug", "username"},
	"org delete": {"slug"}, "backup create": nil, "backup restore": nil,
	"user list": nil, "org list": nil,
}

func required(fs *flag.FlagSet, names ...string) error {
	for _, n := range names {
		if fs.Lookup(n).Value.String() == "" {
			return usageErr("missing --%s", n)
		}
	}
	return nil
}

func (c *cli) dispatch(group string, args []string) error {
	if len(args) == 0 {
		return usageErr("missing command")
	}
	cmd, rest := args[0], args[1:]
	switch group + " " + cmd {
	case "admin init":
		return c.userCreate("admin init", rest, true)
	case "user create":
		return c.userCreate("user create", rest, false)
	case "user list":
		return c.simple(group+" "+cmd, rest, 0, c.userList)
	case "user set-password":
		return c.userSetPassword(rest)
	case "user disable":
		return c.simple("user disable", rest, 1, func(a []string) error { return c.userDisable(a[0], true) })
	case "user enable":
		return c.simple("user enable", rest, 1, func(a []string) error { return c.userDisable(a[0], false) })
	case "user delete":
		return c.simple("user delete", rest, 1, c.userDelete)
	case "org create":
		return c.orgCreate(rest)
	case "org list":
		return c.simple("org list", rest, 0, c.orgList)
	case "org members":
		return c.simple("org members", rest, 1, c.orgMembers)
	case "org archive":
		return c.simple("org archive", rest, 1, func(a []string) error { return c.orgArchive(a[0], true) })
	case "org restore":
		return c.simple("org restore", rest, 1, func(a []string) error { return c.orgArchive(a[0], false) })
	case "org add-user":
		return c.simple("org add-user", rest, 2, c.orgAddUser)
	case "org remove-user":
		return c.simple("org remove-user", rest, 2, c.orgRemoveUser)
	case "org delete":
		return c.orgDelete(rest)
	case "backup create":
		return c.backupCreate(rest)
	case "backup restore":
		return c.backupRestore(rest)
	}
	return usageErr("unknown command %s %s", group, cmd)
}

// simple runs a command that takes only positional arguments.
func (c *cli) simple(name string, args []string, positionals int, fn func([]string) error) error {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	got, err := parseArgs(fs, args, positionals)
	if err != nil {
		return err
	}
	return fn(got)
}

// service loads the configuration and opens the database for one command.
func (c *cli) service() (*admin.Service, func(), error) {
	cfg, err := config.Load(c.environ)
	if err != nil {
		return nil, nil, err
	}
	db, err := database.OpenCLI(c.ctx, cfg.DataDir, database.BeforeUpgrade(preUpgradeBackup(cfg.PreUpgradeBackupDir(), time.Now,
		func(path string, info backup.Info, from, to int64) {
			fmt.Fprintf(c.stderr, "pre-upgrade backup written to %s (schema %d to %d, %s, sha256 %s)\n",
				path, from, to, info.Size(), info.SHA256)
		})))
	if err != nil {
		return nil, nil, err
	}
	return admin.New(db), func() { _ = db.Close() }, nil
}

// with opens the database and runs fn.
func (c *cli) with(fn func(*admin.Service) error) error {
	svc, closeDB, err := c.service()
	if err != nil {
		return err
	}
	defer closeDB()
	return fn(svc)
}

func (c *cli) userCreate(name string, args []string, owner bool) error {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	username := fs.String("username", "", "")
	display := fs.String("display-name", "", "")
	fromStdin := fs.Bool("password-stdin", false, "")
	if _, err := parseArgs(fs, args, 0); err != nil {
		return err
	}
	if err := required(fs, "username", "display-name"); err != nil {
		return err
	}
	canonical, err := admin.CheckUsername(*username)
	if err != nil {
		return err
	}
	if _, err := admin.CheckName(*display); err != nil {
		return err
	}
	password, err := c.readPassword(*fromStdin)
	if err != nil {
		return err
	}
	return c.with(func(svc *admin.Service) error {
		create, verb := svc.CreateUser, "user"
		if owner {
			create, verb = svc.InitOwner, "owner"
		}
		if _, err := create(c.ctx, canonical, *display, password); err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "created %s %s\n", verb, canonical)
		return nil
	})
}

func (c *cli) userSetPassword(args []string) error {
	fs := flag.NewFlagSet("user set-password", flag.ContinueOnError)
	fromStdin := fs.Bool("password-stdin", false, "")
	got, err := parseArgs(fs, args, 1)
	if err != nil {
		return err
	}
	password, err := c.readPassword(*fromStdin)
	if err != nil {
		return err
	}
	return c.with(func(svc *admin.Service) error {
		res, err := svc.SetPassword(c.ctx, got[0], password)
		if err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "password set for %s; %d sessions and %s revoked\n", auth.CanonicalUsername(got[0]), res.SessionsRevoked, apiTokens(res.TokensRevoked))
		return nil
	})
}

func (c *cli) userDisable(username string, disable bool) error {
	return c.with(func(svc *admin.Service) error {
		res, err := svc.SetDisabled(c.ctx, username, disable)
		if err != nil {
			return err
		}
		name := auth.CanonicalUsername(username)
		switch {
		case !res.Changed && disable:
			fmt.Fprintf(c.stdout, "user %s is already disabled\n", name)
		case !res.Changed:
			fmt.Fprintf(c.stdout, "user %s is already enabled\n", name)
		case disable:
			fmt.Fprintf(c.stdout, "disabled user %s; %d sessions and %s revoked\n", name, res.SessionsRevoked, apiTokens(res.TokensRevoked))
		default:
			fmt.Fprintf(c.stdout, "enabled user %s\n", name)
		}
		return nil
	})
}

func (c *cli) userDelete(args []string) error {
	return c.with(func(svc *admin.Service) error {
		if err := svc.DeleteUser(c.ctx, args[0]); err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "deleted user %s\n", auth.CanonicalUsername(args[0]))
		return nil
	})
}

func (c *cli) table() *tabwriter.Writer { return tabwriter.NewWriter(c.stdout, 0, 0, 2, ' ', 0) }

func (c *cli) userList([]string) error {
	return c.with(func(svc *admin.Service) error {
		rows, err := svc.ListUsers(c.ctx)
		if err != nil {
			return err
		}
		w := c.table()
		fmt.Fprintln(w, "USERNAME\tDISPLAY NAME\tOWNER\tSTATUS\tORGANIZATIONS")
		for _, r := range rows {
			owner, status, orgs := "", "enabled", "-"
			if r.Owner {
				owner = "yes"
			}
			if r.Disabled {
				status = "disabled"
			}
			if len(r.Organizations) > 0 {
				orgs = strings.Join(r.Organizations, ",")
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", r.Username, r.DisplayName, owner, status, orgs)
		}
		return w.Flush()
	})
}

func (c *cli) orgCreate(args []string) error {
	fs := flag.NewFlagSet("org create", flag.ContinueOnError)
	name := fs.String("name", "", "")
	slug := fs.String("slug", "", "")
	tz := fs.String("timezone", "", "")
	if _, err := parseArgs(fs, args, 0); err != nil {
		return err
	}
	if err := required(fs, "name", "slug", "timezone"); err != nil {
		return err
	}
	return c.with(func(svc *admin.Service) error {
		if err := svc.CreateOrg(c.ctx, *name, *slug, *tz); err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "created organization %s\n", *slug)
		return nil
	})
}

func (c *cli) orgList([]string) error {
	return c.with(func(svc *admin.Service) error {
		rows, err := svc.ListOrgs(c.ctx)
		if err != nil {
			return err
		}
		w := c.table()
		fmt.Fprintln(w, "SLUG\tNAME\tTIMEZONE\tSTATUS\tMEMBERS")
		for _, r := range rows {
			status := "active"
			if r.Archived {
				status = "archived"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\n", r.Slug, r.Name, r.Timezone, status, r.Members)
		}
		return w.Flush()
	})
}

func (c *cli) orgMembers(args []string) error {
	return c.with(func(svc *admin.Service) error {
		rows, err := svc.OrgMembers(c.ctx, args[0])
		if err != nil {
			return err
		}
		w := c.table()
		fmt.Fprintln(w, "USERNAME\tDISPLAY NAME\tSTATUS")
		for _, r := range rows {
			status := "enabled"
			if r.Disabled {
				status = "disabled"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\n", r.Username, r.DisplayName, status)
		}
		return w.Flush()
	})
}

func (c *cli) orgArchive(slug string, archive bool) error {
	return c.with(func(svc *admin.Service) error {
		res, err := svc.SetArchived(c.ctx, slug, archive)
		if err != nil {
			return err
		}
		switch {
		case !res.Changed && archive:
			fmt.Fprintf(c.stdout, "organization %s is already archived\n", slug)
		case !res.Changed:
			fmt.Fprintf(c.stdout, "organization %s is already active\n", slug)
		case archive:
			fmt.Fprintf(c.stdout, "archived organization %s\n", slug)
		default:
			fmt.Fprintf(c.stdout, "restored organization %s\n", slug)
		}
		return nil
	})
}

func (c *cli) orgAddUser(args []string) error {
	return c.with(func(svc *admin.Service) error {
		res, err := svc.AddMember(c.ctx, args[0], args[1])
		if err != nil {
			return err
		}
		user := auth.CanonicalUsername(args[1])
		if !res.Changed {
			fmt.Fprintf(c.stdout, "user %s is already a member of %s\n", user, args[0])
			return nil
		}
		fmt.Fprintf(c.stdout, "added %s to %s\n", user, args[0])
		return nil
	})
}

func (c *cli) orgRemoveUser(args []string) error {
	return c.with(func(svc *admin.Service) error {
		res, err := svc.RemoveMember(c.ctx, args[0], args[1])
		if err != nil {
			return err
		}
		fmt.Fprintf(c.stdout, "removed %s from %s; %s revoked\n", auth.CanonicalUsername(args[1]), args[0], apiTokens(res.TokensRevoked))
		return nil
	})
}

// apiTokens counts tokens in words: "1 API token", "2 API tokens".
func apiTokens(n int64) string {
	if n == 1 {
		return "1 API token"
	}
	return fmt.Sprintf("%d API tokens", n)
}

const maxPasswordInput = 64 << 10

// readPassword reads a password from the first line of stdin
// (--password-stdin) or prompts twice on the terminal.
func (c *cli) readPassword(fromStdin bool) (string, error) {
	if fromStdin {
		line, err := bufio.NewReader(io.LimitReader(c.stdin, maxPasswordInput)).ReadBytes('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read password: %w", err)
		}
		if len(line) == 0 {
			return "", errors.New("no password on stdin")
		}
		line = bytes.TrimSuffix(line, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		return checkPassword(string(line))
	}
	f, ok := c.stdin.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return "", &usageError{msg: "stdin is not a terminal; use --password-stdin"}
	}
	prompt := func(label string) (string, error) {
		fmt.Fprint(c.stderr, label)
		raw, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(c.stderr)
		return string(raw), err
	}
	first, err := prompt("Password: ")
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	second, err := prompt("Repeat password: ")
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	if first != second {
		return "", errors.New("passwords do not match")
	}
	return checkPassword(first)
}

func checkPassword(pw string) (string, error) {
	if err := auth.ValidatePassword(pw); err != nil {
		return "", err
	}
	return pw, nil
}
