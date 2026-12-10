package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

func TestMain(m *testing.M) {
	auth.SetHashParams(auth.HashParams{Time: 1, MemoryKiB: 64, Threads: 1})
	os.Exit(m.Run())
}

const pw = "correct-horse-example-1"

// cliRun runs one CLI command against dir with stdin as given.
func cliRun(t *testing.T, dir, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(context.Background(), args, []string{"TIMEKEEPR_DATA_DIR=" + dir}, strings.NewReader(stdin), &out, &errb)
	return code, out.String(), errb.String()
}

func mustCLI(t *testing.T, dir, stdin string, args ...string) string {
	t.Helper()
	code, out, errs := cliRun(t, dir, stdin, args...)
	if code != 0 {
		t.Fatalf("%v: exit %d: %s", args, code, errs)
	}
	return out
}

func expect(t *testing.T, dir, stdin string, wantCode int, wantOut, wantErr string, args ...string) {
	t.Helper()
	code, out, errs := cliRun(t, dir, stdin, args...)
	if code != wantCode || out != wantOut || (wantErr != "" && !strings.HasPrefix(errs, wantErr)) || (wantErr == "" && errs != "") {
		t.Errorf("%v:\n  code %d (want %d)\n  out  %q (want %q)\n  err  %q (want prefix %q)", args, code, wantCode, out, wantOut, errs, wantErr)
	}
}

func openDB(t *testing.T, dir string) *database.DB {
	t.Helper()
	db, err := database.OpenCLI(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

type event struct{ actorKind, source, action, resourceType, changes, org string }

func events(t *testing.T, dir string) []event {
	t.Helper()
	db := openDB(t, dir)
	rows, err := db.SQL().Query(`SELECT actor_kind, source, action, resource_type, coalesce(changes,''), coalesce(organization_id,'') FROM audit_events ORDER BY occurred_at, rowid`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []event
	for rows.Next() {
		var e event
		if err := rows.Scan(&e.actorKind, &e.source, &e.action, &e.resourceType, &e.changes, &e.org); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func TestAdminInit(t *testing.T) {
	dir := t.TempDir()
	expect(t, dir, pw+"\n", 0, "created owner alice\n", "", "admin", "init", "--username", "Alice", "--display-name", " Alice Example ", "--password-stdin")
	expect(t, dir, pw+"\n", 1, "", "timekeepr: an owner already exists (alice)\n", "admin", "init", "--username", "bob", "--display-name", "Bob", "--password-stdin")
	ev := events(t, dir)
	if len(ev) != 1 || ev[0] != (event{"operator", "cli", "instance.owner_created", "user", `{"display_name":"Alice Example","username":"alice"}`, ""}) {
		t.Fatalf("%+v", ev)
	}
	var users int
	if err := openDB(t, dir).SQL().QueryRow("SELECT count(*) FROM users").Scan(&users); err != nil || users != 1 {
		t.Fatal(users, err)
	}
	expect(t, dir, "", 2, "", "timekeepr: missing --username\n", "admin", "init", "--display-name", "X")
}

func TestUserCreateAndPasswordInput(t *testing.T) {
	dir := t.TempDir()
	expect(t, dir, pw+"\r\nignored\n", 0, "created user alice\n", "", "user", "create", "--username", "Alice", "--display-name", "Alice Example", "--password-stdin")
	// The stored hash verifies against the first line only, without CR or LF.
	u, err := openDB(t, dir).Queries().GetUserByUsername(context.Background(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := auth.VerifyPassword(u.PasswordHash.String, pw); !ok || err != nil {
		t.Fatalf("hash does not match the first line: %v %v", ok, err)
	}
	if u.IsOwner != 0 || u.DisabledAt.Valid || u.DisplayName != "Alice Example" {
		t.Fatalf("%+v", u)
	}
	expect(t, dir, pw+"\n", 1, "", "timekeepr: username alice is taken\n", "user", "create", "--username", " ALICE ", "--display-name", "A", "--password-stdin")
	// Passwords are accepted without a final newline.
	expect(t, dir, pw, 0, "created user bob\n", "", "user", "create", "--username", "bob", "--display-name", "Bob", "--password-stdin")

	const nameMsg = "timekeepr: invalid name; use 1-100 characters without control characters\n"
	for _, tc := range []struct {
		stdin, want string
		args        []string
	}{
		{pw, "timekeepr: invalid username; use 2-64 characters: a-z, 0-9, dot, underscore or hyphen, starting with a letter or digit\n", []string{"--username", "a", "--display-name", "X"}},
		{pw, "timekeepr: invalid username; use 2-64 characters: a-z, 0-9, dot, underscore or hyphen, starting with a letter or digit\n", []string{"--username", "-bad", "--display-name", "X"}},
		{pw, nameMsg, []string{"--username", "carol", "--display-name", "  "}},
		{pw, nameMsg, []string{"--username", "carol", "--display-name", "Bad\x07Name"}},
		{pw, nameMsg, []string{"--username", "carol", "--display-name", strings.Repeat("x", 101)}},
		{"short\n", "timekeepr: password must be at least 12 characters\n", []string{"--username", "carol", "--display-name", "C"}},
		{strings.Repeat("a", 257) + "\n", "timekeepr: password must be at most 256 bytes\n", []string{"--username", "carol", "--display-name", "C"}},
		{"\xff\xfe-not-utf8-password\n", "timekeepr: password must be valid UTF-8\n", []string{"--username", "carol", "--display-name", "C"}},
		{"", "timekeepr: no password on stdin\n", []string{"--username", "carol", "--display-name", "C"}},
	} {
		expect(t, dir, tc.stdin, 1, "", tc.want, append([]string{"user", "create", "--password-stdin"}, tc.args...)...)
	}
	// 100 runes is a valid name even when it is more than 100 bytes.
	expect(t, dir, pw, 0, "created user carol\n", "", "user", "create", "--username", "carol", "--display-name", strings.Repeat("é", 100), "--password-stdin")

	expect(t, dir, "", 2, "", "timekeepr: stdin is not a terminal; use --password-stdin", "user", "create", "--username", "dave", "--display-name", "D")
	code, _, errs := cliRun(t, dir, pw, "user", "create", "--username", "dave", "--display-name", "D", "--password", pw)
	if code != 2 || strings.Contains(errs, pw) {
		t.Errorf("--password: code %d err %q", code, errs)
	}
	ev := events(t, dir)
	for _, e := range ev {
		if strings.Contains(e.changes, pw) || strings.Contains(e.changes, "argon2") {
			t.Fatalf("secret in audit: %+v", e)
		}
	}
	if len(ev) != 3 || ev[0].action != "user.created" || ev[0].changes != `{"display_name":"Alice Example","username":"alice"}` {
		t.Fatalf("%+v", ev)
	}
}

func TestUserListTable(t *testing.T) {
	dir := t.TempDir()
	mustCLI(t, dir, pw, "admin", "init", "--username", "owner", "--display-name", "Olivia Owner", "--password-stdin")
	mustCLI(t, dir, pw, "user", "create", "--username", "alice", "--display-name", "Alice Example", "--password-stdin")
	mustCLI(t, dir, pw, "user", "create", "--username", "bob", "--display-name", "Bob", "--password-stdin")
	mustCLI(t, dir, "", "org", "create", "--name", "Example Company", "--slug", "example", "--timezone", "Europe/Amsterdam")
	mustCLI(t, dir, "", "org", "create", "--name", "Sample Studio", "--slug", "sample", "--timezone", "Europe/Amsterdam")
	mustCLI(t, dir, "", "org", "add-user", "sample", "alice")
	mustCLI(t, dir, "", "org", "add-user", "example", "alice")
	mustCLI(t, dir, "", "user", "disable", "bob")
	want := "USERNAME  DISPLAY NAME   OWNER  STATUS    ORGANIZATIONS\n" +
		"alice     Alice Example         enabled   example,sample\n" +
		"bob       Bob                   disabled  -\n" +
		"owner     Olivia Owner   yes    enabled   -\n"
	expect(t, dir, "", 0, want, "", "user", "list")
	want = "SLUG     NAME             TIMEZONE          STATUS  MEMBERS\n" +
		"example  Example Company  Europe/Amsterdam  active  1\n" +
		"sample   Sample Studio    Europe/Amsterdam  active  1\n"
	if out := mustCLI(t, dir, "", "org", "list"); out != want {
		t.Errorf("org list:\n%s\nwant\n%s", out, want)
	}
}

func TestUserLifecycle(t *testing.T) {
	dir := t.TempDir()
	mustCLI(t, dir, pw, "admin", "init", "--username", "owner", "--display-name", "Owner", "--password-stdin")
	mustCLI(t, dir, pw, "user", "create", "--username", "alice", "--display-name", "Alice", "--password-stdin")
	db := openDB(t, dir)
	ctx := context.Background()
	alice, _ := db.Queries().GetUserByUsername(ctx, "alice")
	for _, id := range []string{"s1", "s2"} {
		if err := db.Queries().InsertSession(ctx, dbq.InsertSessionParams{ID: id, TokenDigest: id, UserID: alice.ID,
			CreatedAt: "2026-01-01T00:00:00.000Z", LastSeenAt: "2026-01-01T00:00:00.000Z", ExpiresAt: "2099-01-01T00:00:00.000Z"}); err != nil {
			t.Fatal(err)
		}
	}
	revoked := func() int {
		var n int
		if err := db.SQL().QueryRow("SELECT count(*) FROM sessions WHERE revoked_at IS NOT NULL").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	expect(t, dir, "new-password-example\n", 0, "password set for alice; 2 sessions and 0 API tokens revoked\n", "", "user", "set-password", "Alice", "--password-stdin")
	if revoked() != 2 {
		t.Fatal("sessions were not revoked")
	}
	if err := db.Queries().InsertSession(ctx, dbq.InsertSessionParams{ID: "s3", TokenDigest: "s3", UserID: alice.ID,
		CreatedAt: "2026-01-01T00:00:00.000Z", LastSeenAt: "2026-01-01T00:00:00.000Z", ExpiresAt: "2099-01-01T00:00:00.000Z"}); err != nil {
		t.Fatal(err)
	}
	// Flags may come after the positional argument.
	expect(t, dir, "", 0, "disabled user alice; 1 sessions and 0 API tokens revoked\n", "", "user", "disable", "alice")
	expect(t, dir, "", 0, "user alice is already disabled\n", "", "user", "disable", "alice")
	expect(t, dir, "", 0, "enabled user alice\n", "", "user", "enable", "alice")
	expect(t, dir, "", 0, "user alice is already enabled\n", "", "user", "enable", "alice")
	expect(t, dir, "", 1, "", "timekeepr: the owner account cannot be disabled\n", "user", "disable", "owner")
	expect(t, dir, "", 1, "", "timekeepr: the owner account cannot be deleted\n", "user", "delete", "owner")
	expect(t, dir, "", 1, "", "timekeepr: user alice has history; disable the account instead\n", "user", "delete", "alice")
	expect(t, dir, "", 1, "", "timekeepr: no user nobody\n", "user", "disable", "Nobody")
	expect(t, dir, pw, 1, "", "timekeepr: no user nobody\n", "user", "set-password", "nobody", "--password-stdin")

	mustCLI(t, dir, pw, "user", "create", "--username", "temp", "--display-name", "Temp", "--password-stdin")
	// A user that exists only as the subject of operator events can be deleted.
	expect(t, dir, "", 0, "deleted user temp\n", "", "user", "delete", "temp")
	var n int
	if err := db.SQL().QueryRow("SELECT count(*) FROM audit_events WHERE action = 'user.deleted' AND changes = '{\"username\":\"temp\"}'").Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	// A removed membership is history too.
	mustCLI(t, dir, pw, "user", "create", "--username", "erin", "--display-name", "Erin", "--password-stdin")
	mustCLI(t, dir, "", "org", "create", "--name", "Example Company", "--slug", "example", "--timezone", "UTC")
	mustCLI(t, dir, "", "org", "add-user", "example", "erin")
	mustCLI(t, dir, "", "org", "remove-user", "example", "erin")
	expect(t, dir, "", 1, "", "timekeepr: user erin has history; disable the account instead\n", "user", "delete", "erin")

	var actions []string
	for _, e := range events(t, dir) {
		actions = append(actions, e.action)
		if e.actorKind != "operator" || e.source != "cli" {
			t.Errorf("%+v", e)
		}
	}
	want := "instance.owner_created user.created user.password_set user.disabled user.enabled user.created user.deleted user.created organization.created membership.added membership.removed"
	if got := strings.Join(actions, " "); got != want {
		t.Errorf("actions:\n%s\nwant\n%s", got, want)
	}
	// The first events carry the revoked-session counts.
	ev := events(t, dir)
	if ev[2].changes != `{"sessions_revoked":2,"tokens_revoked":0}` || ev[3].changes != `{"sessions_revoked":1,"tokens_revoked":0}` {
		t.Errorf("%+v %+v", ev[2], ev[3])
	}
}

func TestOrganizationCommands(t *testing.T) {
	dir := t.TempDir()
	mustCLI(t, dir, pw, "user", "create", "--username", "alice", "--display-name", "Alice Example", "--password-stdin")
	mustCLI(t, dir, pw, "user", "create", "--username", "bob", "--display-name", "Bob Example", "--password-stdin")
	expect(t, dir, "", 0, "created organization example\n", "", "org", "create", "--name", " Example Company ", "--slug", "example", "--timezone", "Europe/Amsterdam")
	expect(t, dir, "", 1, "", "timekeepr: slug example is taken\n", "org", "create", "--name", "Other", "--slug", "example", "--timezone", "UTC")
	const slugMsg = "timekeepr: invalid slug; use 1-40 characters: a-z, 0-9 or hyphen, not starting or ending with a hyphen\n"
	for _, slug := range []string{"-x", "x-", "Example", "a_b", strings.Repeat("a", 41), ""} {
		code, out, errs := cliRun(t, dir, "", "org", "create", "--name", "N", "--slug", slug, "--timezone", "UTC")
		if slug == "" {
			if code != 2 {
				t.Errorf("empty slug: %d", code)
			}
			continue
		}
		if code != 1 || out != "" || errs != slugMsg {
			t.Errorf("slug %q: %d %q", slug, code, errs)
		}
	}
	expect(t, dir, "", 0, "created organization a\n", "", "org", "create", "--name", "A", "--slug", "a", "--timezone", "UTC")
	expect(t, dir, "", 0, "created organization "+strings.Repeat("a", 40)+"\n", "", "org", "create", "--name", "A", "--slug", strings.Repeat("a", 40), "--timezone", "UTC")
	for _, tz := range []string{"Local", "Mars/Olympus", "nonsense"} {
		expect(t, dir, "", 1, "", "timekeepr: unknown timezone "+tz+"; use an IANA name such as Europe/Amsterdam\n", "org", "create", "--name", "N", "--slug", "tz", "--timezone", tz)
	}
	expect(t, dir, "", 1, "", "timekeepr: invalid name; use 1-100 characters without control characters\n", "org", "create", "--name", " ", "--slug", "tz", "--timezone", "UTC")

	expect(t, dir, "", 0, "added alice to example\n", "", "org", "add-user", "example", "Alice")
	expect(t, dir, "", 0, "user alice is already a member of example\n", "", "org", "add-user", "example", "alice")
	expect(t, dir, "", 1, "", "timekeepr: no organization nope\n", "org", "add-user", "nope", "alice")
	expect(t, dir, "", 1, "", "timekeepr: no user ghost\n", "org", "add-user", "example", "ghost")
	expect(t, dir, "", 1, "", "timekeepr: user bob is not a member of example\n", "org", "remove-user", "example", "bob")
	mustCLI(t, dir, "", "user", "disable", "bob")
	expect(t, dir, "", 0, "added bob to example\n", "", "org", "add-user", "example", "bob")
	want := "USERNAME  DISPLAY NAME   STATUS\nalice     Alice Example  enabled\nbob       Bob Example    disabled\n"
	if out := mustCLI(t, dir, "", "org", "members", "example"); out != want {
		t.Errorf("members:\n%q\nwant\n%q", out, want)
	}
	expect(t, dir, "", 0, "removed bob from example; 0 API tokens revoked\n", "", "org", "remove-user", "example", "bob")
	expect(t, dir, "", 0, "added bob to example\n", "", "org", "add-user", "example", "bob") // reactivation

	expect(t, dir, "", 0, "archived organization example\n", "", "org", "archive", "example")
	expect(t, dir, "", 0, "organization example is already archived\n", "", "org", "archive", "example")
	expect(t, dir, "", 1, "", "timekeepr: organization example is archived; restore it first\n", "org", "add-user", "example", "alice")
	expect(t, dir, "", 0, "removed bob from example; 0 API tokens revoked\n", "", "org", "remove-user", "example", "bob") // allowed while archived
	expect(t, dir, "", 0, "restored organization example\n", "", "org", "restore", "example")
	expect(t, dir, "", 0, "organization example is already active\n", "", "org", "restore", "example")
	expect(t, dir, "", 1, "", "timekeepr: no organization nope\n", "org", "archive", "nope")
	expect(t, dir, "", 2, "", "timekeepr: missing --backup\n", "org", "delete", "example")

	var actions []string
	for _, e := range events(t, dir) {
		actions = append(actions, e.action)
	}
	want = "user.created user.created organization.created organization.created organization.created membership.added user.disabled " +
		"membership.added membership.removed membership.added organization.archived membership.removed organization.restored"
	if got := strings.Join(actions, " "); got != want {
		t.Errorf("actions:\n%s\nwant\n%s", got, want)
	}
}

func TestMembershipEventsCarryTheOrganization(t *testing.T) {
	dir := t.TempDir()
	mustCLI(t, dir, pw, "user", "create", "--username", "alice", "--display-name", "A", "--password-stdin")
	mustCLI(t, dir, "", "org", "create", "--name", "Example Company", "--slug", "example", "--timezone", "UTC")
	mustCLI(t, dir, "", "org", "add-user", "example", "alice")
	mustCLI(t, dir, "", "org", "archive", "example")
	var withOrg []string
	for _, e := range events(t, dir) {
		if e.org != "" {
			withOrg = append(withOrg, e.action+":"+e.resourceType)
		}
	}
	if got := strings.Join(withOrg, " "); got != "organization.created:organization membership.added:membership organization.archived:organization" {
		t.Fatal(got)
	}
}

func TestUsageErrors(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"user"}, {"user", "bogus"}, {"org", "bogus"}, {"admin", "bogus"}, {"user", "disable"}, {"org", "add-user", "x"},
		{"org", "members"}, {"user", "list", "extra"}, {"user", "create", "--bogus"}, {"org", "create", "--name", "N"},
	} {
		code, out, errs := cliRun(t, dir, "", args...)
		if code != 2 || out != "" || !strings.HasPrefix(errs, "timekeepr: ") || !strings.Contains(errs, "Usage:") {
			t.Errorf("%v: code %d out %q err %q", args, code, out, errs)
		}
	}
	expect(t, dir, "", 2, "", "timekeepr: missing <username>\n", "user", "disable")
	expect(t, dir, "", 2, "", "timekeepr: missing <username>\n", "org", "add-user", "x")
}

func TestCLIConfigAndSideBySideServer(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	// An invalid server variable fails the CLI with the same message.
	code := run(context.Background(), []string{"user", "list"}, []string{"TIMEKEEPR_DATA_DIR=" + dir, "TIMEKEEPR_LOG_LEVEL=loud"}, strings.NewReader(""), &out, &errb)
	if code != 1 || errb.String() != "timekeepr: config: TIMEKEEPR_LOG_LEVEL must be debug, info, warn or error\n" {
		t.Fatalf("%d %q", code, errb.String())
	}
	// No external origin is needed.
	mustCLI(t, dir, "", "user", "list")

	server, err := database.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	expect(t, dir, pw, 0, "created user alice\n", "", "user", "create", "--username", "alice", "--display-name", "Alice", "--password-stdin")
	if _, err := server.Queries().GetUserByUsername(context.Background(), "alice"); err != nil {
		t.Fatalf("the running server cannot see the CLI write: %v", err)
	}
	_, err = server.SQL().Exec("INSERT INTO goose_db_version (version_id, is_applied) VALUES (9, 1)")
	if err != nil {
		t.Fatal(err)
	}
	expect(t, dir, "", 1, "", "timekeepr: database schema version 9 does not match this binary (6); run the same TimeKeepr version as the server\n", "user", "list")
}

func TestCLIWithoutADatabaseWhileServerHoldsTheLock(t *testing.T) {
	dir := t.TempDir()
	server, err := database.Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	if err := os.Remove(dir + "/timekeepr.db"); err != nil {
		t.Fatal(err)
	}
	code, _, errs := cliRun(t, dir, "", "user", "list")
	if code != 1 || errs != "timekeepr: no database in "+dir+"\n" {
		t.Fatalf("%d %q", code, errs)
	}
}

// withToken gives a member an API token as the web settings would.
func withToken(t *testing.T, dir, slug, username string) string {
	t.Helper()
	ctx := context.Background()
	db, err := database.OpenCLI(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var org, user string
	if err := db.SQL().QueryRow("SELECT id FROM organizations WHERE slug = ?", slug).Scan(&org); err != nil {
		t.Fatal(err)
	}
	if err := db.SQL().QueryRow("SELECT id FROM users WHERE username = ?", username).Scan(&user); err != nil {
		t.Fatal(err)
	}
	out, err := (&tokens.Service{DB: db}).Create(ctx, org, user, "Agent", tokens.PresetAgent, 90)
	if err != nil {
		t.Fatal(err)
	}
	return out.Secret
}

func TestTokenRevocationLines(t *testing.T) {
	dir := t.TempDir()
	for _, slug := range []string{"example", "sample"} {
		mustCLI(t, dir, "", "org", "create", "--name", slug, "--slug", slug, "--timezone", "UTC")
	}
	mustCLI(t, dir, pw, "user", "create", "--username", "alice", "--display-name", "Alice", "--password-stdin")
	mustCLI(t, dir, "", "org", "add-user", "example", "alice")
	mustCLI(t, dir, "", "org", "add-user", "sample", "alice")

	withToken(t, dir, "example", "alice")
	expect(t, dir, "new-password-example\n", 0, "password set for alice; 0 sessions and 1 API token revoked\n", "",
		"user", "set-password", "alice", "--password-stdin")
	withToken(t, dir, "example", "alice")
	withToken(t, dir, "sample", "alice")
	expect(t, dir, "", 0, "disabled user alice; 0 sessions and 2 API tokens revoked\n", "", "user", "disable", "alice")
	mustCLI(t, dir, "", "user", "enable", "alice")
	withToken(t, dir, "example", "alice")
	withToken(t, dir, "sample", "alice")
	expect(t, dir, "", 0, "removed alice from example; 1 API token revoked\n", "", "org", "remove-user", "example", "alice")

	file := filepath.Join(t.TempDir(), "b.sqlite")
	mustCLI(t, dir, "", "backup", "create", "--output", file)
	out := mustCLI(t, dir, "", "backup", "restore", "--input", file, "--yes")
	if !strings.HasSuffix(out, "; 0 sessions and 1 API token revoked\n") {
		t.Errorf("%q", out)
	}
	mustCLI(t, dir, "", "org", "add-user", "example", "alice")
	withToken(t, dir, "sample", "alice")
	mustCLI(t, dir, "", "org", "archive", "sample")
	out = mustCLI(t, dir, "", "org", "delete", "sample", "--backup", filepath.Join(t.TempDir(), "d.sqlite"), "--confirm", "sample")
	if !strings.Contains(out, "1 memberships, 3 API tokens, ") {
		t.Errorf("%q", out)
	}

	var removed, restored []string
	for _, e := range events(t, dir) {
		switch e.action {
		case "membership.removed":
			removed = append(removed, e.changes)
		case "instance.restored":
			restored = append(restored, e.changes)
		case "api_token.revoked":
			t.Errorf("hooks write no per-token events: %+v", e)
		}
	}
	if len(removed) != 1 || removed[0] != `{"tokens_revoked":1}` {
		t.Error("membership.removed", removed)
	}
	if len(restored) != 1 || !strings.Contains(restored[0], `"tokens_revoked":1`) {
		t.Error("instance.restored", restored)
	}
}
