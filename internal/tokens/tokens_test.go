package tokens_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/bart-sysf/timekeepr/internal/admin"
	"github.com/bart-sysf/timekeepr/internal/auth"
	"github.com/bart-sysf/timekeepr/internal/catalog"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/tokens"
)

var ctx = context.Background()

func TestMain(m *testing.M) {
	auth.SetHashParams(auth.HashParams{Time: 1, MemoryKiB: 64, Threads: 1})
	m.Run()
}

type env struct {
	t                      *testing.T
	db                     *database.DB
	svc                    *tokens.Service
	admin                  *admin.Service
	now                    time.Time
	org, other, alice, bob string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	db, err := database.Open(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	e := &env{t: t, db: db, now: time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)}
	clock := func() time.Time { return e.now }
	e.svc = &tokens.Service{DB: db, Now: clock}
	e.admin = admin.New(db)
	e.admin.Now = clock
	for _, name := range []string{"alice", "bob"} {
		_, err := e.admin.CreateUser(ctx, name, name+" Example", "correct-horse-example-1")
		e.must(err)
	}
	for _, slug := range []string{"example", "sample"} {
		e.must(e.admin.CreateOrg(ctx, slug, slug, "Europe/Amsterdam"))
		for _, name := range []string{"alice", "bob"} {
			_, err := e.admin.AddMember(ctx, slug, name)
			e.must(err)
		}
	}
	e.org = e.value("SELECT id FROM organizations WHERE slug = 'example'")
	e.other = e.value("SELECT id FROM organizations WHERE slug = 'sample'")
	e.alice = e.value("SELECT id FROM users WHERE username = 'alice'")
	e.bob = e.value("SELECT id FROM users WHERE username = 'bob'")
	return e
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) value(query string, args ...any) string {
	e.t.Helper()
	var out string
	e.must(e.db.SQL().QueryRow(query, args...).Scan(&out))
	return out
}

func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	_, err := e.db.SQL().Exec(query, args...)
	e.must(err)
}

func (e *env) create(label string) tokens.Created {
	e.t.Helper()
	out, err := e.svc.Create(ctx, e.org, e.alice, label, tokens.PresetAgent, 90)
	e.must(err)
	return out
}

func TestTokenFormatAndDigest(t *testing.T) {
	e := newEnv(t)
	got := e.create("Agent")
	if len(got.Secret) != 47 || !regexp.MustCompile(`^tkr_[A-Za-z0-9_-]{43}$`).MatchString(got.Secret) {
		t.Fatalf("secret %q", got.Secret)
	}
	sum := sha256.Sum256([]byte(got.Secret))
	want := hex.EncodeToString(sum[:])
	if tokens.Digest(got.Secret) != want || e.value("SELECT token_digest FROM api_tokens") != want {
		t.Error("the digest is not the SHA-256 of the whole secret")
	}
	if got.Token.Hint != got.Secret[:8] || e.value("SELECT token_hint FROM api_tokens") != got.Secret[:8] {
		t.Errorf("hint %q", got.Token.Hint)
	}
	if again := e.create("Other"); again.Secret == got.Secret {
		t.Error("secrets repeat")
	}
	for _, query := range []string{
		"SELECT group_concat(id || label || preset || token_digest || token_hint) FROM api_tokens",
		"SELECT group_concat(coalesce(changes, '')) FROM audit_events",
	} {
		if strings.Contains(e.value(query), got.Secret[8:]) {
			t.Errorf("%s holds the secret", query)
		}
	}
}

func TestTokenCreate(t *testing.T) {
	e := newEnv(t)
	got, err := e.svc.Create(ctx, e.org, e.alice, "  Agent  ", tokens.PresetReports, 30)
	e.must(err)
	want := tokens.Token{ID: got.Token.ID, Label: "Agent", Preset: "agent-reports", Hint: got.Secret[:8],
		CreatedAt: "2027-03-01T12:00:00.000Z", ExpiresAt: "2027-03-31T12:00:00.000Z"}
	if got.Token != want {
		t.Fatalf("%+v", got.Token)
	}
	raw, err := json.Marshal(got)
	e.must(err)
	for _, part := range []string{`"token":{"id":`, `"secret":"tkr_`, `"last_used_at":null`, `"expired":false`, `"hint":"tkr_`} {
		if !strings.Contains(string(raw), part) {
			t.Errorf("%s lacks %s", raw, part)
		}
	}
	event := e.value(`SELECT organization_id || '|' || actor_kind || '|' || actor_user_id || '|' || source || '|' || resource_type || '|' ||
		resource_id || '|' || changes || '|' || coalesce(token_id, 'none') FROM audit_events WHERE action = 'api_token.created'`)
	if want := e.org + "|user|" + e.alice + "|ui|api_token|" + got.Token.ID +
		`|{"expires_at":"2027-03-31T12:00:00.000Z","label":"Agent","preset":"agent-reports"}|none`; event != want {
		t.Errorf("event %s\nwant  %s", event, want)
	}

	for name, tc := range map[string]struct {
		label, preset string
		days          int
		field, code   string
	}{
		"empty label":       {"   ", tokens.PresetAgent, 90, "label", "required"},
		"long label":        {strings.Repeat("é", 101), tokens.PresetAgent, 90, "label", "invalid"},
		"control character": {"a\nb", tokens.PresetAgent, 90, "label", "invalid"},
		"unknown preset":    {"a", "admin", 90, "preset", "invalid"},
		"missing preset":    {"a", "", 90, "preset", "invalid"},
		"missing days":      {"a", tokens.PresetAgent, 0, "expires_in_days", "required"},
		"other days":        {"a", tokens.PresetAgent, 31, "expires_in_days", "invalid"},
		"negative days":     {"a", tokens.PresetAgent, -1, "expires_in_days", "invalid"},
	} {
		_, err := e.svc.Create(ctx, e.org, e.alice, tc.label, tc.preset, tc.days)
		var fe *catalog.FieldError
		if !errors.As(err, &fe) || fe.Field != tc.field || fe.Code != tc.code {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, err = e.svc.Create(ctx, e.org, e.alice, strings.Repeat("é", 100), tokens.PresetAgent, 365)
	e.must(err)
}

func TestTokenLimit(t *testing.T) {
	e := newEnv(t)
	var first tokens.Created
	for i := range 20 {
		got := e.create(fmt.Sprint("t", i))
		if i == 0 {
			first = got
		}
	}
	_, err := e.svc.Create(ctx, e.org, e.alice, "one more", tokens.PresetAgent, 90)
	var fe *catalog.FieldError
	if !errors.As(err, &fe) || fe.Field != "label" || fe.Code != "limit" {
		t.Fatalf("%v", err)
	}
	// Another member and another organization have their own limit.
	for _, owner := range [][2]string{{e.org, e.bob}, {e.other, e.alice}} {
		_, err := e.svc.Create(ctx, owner[0], owner[1], "x", tokens.PresetAgent, 90)
		e.must(err)
	}
	// Revoked and expired tokens don't count.
	_, err = e.svc.Revoke(ctx, e.org, e.alice, first.Token.ID)
	e.must(err)
	e.create("after revoke")
	e.now = e.now.Add(90 * 24 * time.Hour)
	e.create("after expiry")
}

func TestTokenList(t *testing.T) {
	e := newEnv(t)
	short, err := e.svc.Create(ctx, e.org, e.alice, "short", tokens.PresetAgent, 30)
	e.must(err)
	e.now = e.now.Add(time.Hour)
	long := e.create("long")
	e.now = e.now.Add(time.Hour)
	gone := e.create("gone")
	_, err = e.svc.Revoke(ctx, e.org, e.alice, gone.Token.ID)
	e.must(err)
	_, err = e.svc.Create(ctx, e.org, e.bob, "bob's", tokens.PresetAgent, 90)
	e.must(err)
	_, err = e.svc.Create(ctx, e.other, e.alice, "elsewhere", tokens.PresetAgent, 90)
	e.must(err)
	e.now = e.now.Add(31 * 24 * time.Hour)
	got, err := e.svc.List(ctx, e.org, e.alice)
	e.must(err)
	if len(got) != 2 || got[0].ID != long.Token.ID || got[1].ID != short.Token.ID || got[0].Expired || !got[1].Expired {
		t.Fatalf("%+v", got)
	}
	empty, err := e.svc.List(ctx, e.other, e.bob)
	e.must(err)
	if empty == nil || len(empty) != 0 {
		t.Fatalf("%#v", empty)
	}
}

func TestTokenRevoke(t *testing.T) {
	e := newEnv(t)
	got := e.create("Agent")
	for name, args := range map[string][3]string{
		"another user":         {e.org, e.bob, got.Token.ID},
		"another organization": {e.other, e.alice, got.Token.ID},
		"unknown":              {e.org, e.alice, "0193b6a2-7c1e-7d3a-9f00-2b6d8e4a1c55"},
	} {
		if _, err := e.svc.Revoke(ctx, args[0], args[1], args[2]); !errors.Is(err, tokens.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
	out, err := e.svc.Revoke(ctx, e.org, e.alice, got.Token.ID)
	e.must(err)
	if out != got.Token {
		t.Errorf("%+v", out)
	}
	if _, err := e.svc.Revoke(ctx, e.org, e.alice, got.Token.ID); !errors.Is(err, tokens.ErrNotFound) {
		t.Errorf("second revoke: %v", err)
	}
	if n := e.value("SELECT count(*) FROM api_tokens WHERE revoked_at IS NOT NULL"); n != "1" {
		t.Error("the row is gone", n)
	}
	event := e.value(`SELECT organization_id || '|' || actor_user_id || '|' || source || '|' || resource_id || '|' || changes
		FROM audit_events WHERE action = 'api_token.revoked'`)
	if want := e.org + "|" + e.alice + "|ui|" + got.Token.ID + `|{"reason":"user"}`; event != want {
		t.Errorf("event %s", event)
	}
}

func TestTokenAuthenticate(t *testing.T) {
	e := newEnv(t)
	got := e.create("Agent")
	p, err := e.svc.Authenticate(ctx, got.Secret)
	e.must(err)
	want := auth.Principal{UserID: e.alice, Username: "alice", DisplayName: "alice Example", TokenID: got.Token.ID,
		TokenOrgID: e.org, Preset: tokens.PresetAgent}
	if p != want || !p.IsToken() || p.Source() != "api" {
		t.Fatalf("%+v", p)
	}
	if session := (auth.Principal{UserID: e.alice, SessionID: "s"}); session.IsToken() || session.Source() != "ui" {
		t.Error("a session principal")
	}

	used := func() string { return e.value("SELECT coalesce(last_used_at, 'never') FROM api_tokens") }
	if used() != "2027-03-01T12:00:00.000Z" {
		t.Fatalf("first use %s", used())
	}
	e.now = e.now.Add(15*time.Minute - time.Millisecond)
	_, err = e.svc.Authenticate(ctx, got.Secret)
	e.must(err)
	if used() != "2027-03-01T12:00:00.000Z" {
		t.Errorf("touched too soon %s", used())
	}
	e.now = e.now.Add(time.Millisecond)
	_, err = e.svc.Authenticate(ctx, got.Secret)
	e.must(err)
	if used() != "2027-03-01T12:15:00.000Z" {
		t.Errorf("not touched %s", used())
	}
	list, err := e.svc.List(ctx, e.org, e.alice)
	e.must(err)
	if list[0].LastUsedAt == nil || *list[0].LastUsedAt != used() {
		t.Errorf("%+v", list[0])
	}

	// A failed write never denies the request.
	e.exec("CREATE TRIGGER injected BEFORE UPDATE ON api_tokens BEGIN SELECT RAISE(ABORT, 'injected'); END")
	e.now = e.now.Add(time.Hour)
	if _, err := e.svc.Authenticate(ctx, got.Secret); err != nil {
		t.Error(err)
	}
	// An archived organization does not block authentication.
	e.exec("DROP TRIGGER injected")
	_, err = e.admin.SetArchived(ctx, "example", true)
	e.must(err)
	if _, err := e.svc.Authenticate(ctx, got.Secret); err != nil {
		t.Error(err)
	}
}

func TestTokenAuthenticateFailures(t *testing.T) {
	e := newEnv(t)
	got := e.create("Agent")
	refused := func(name, secret string) {
		t.Helper()
		if p, err := e.svc.Authenticate(ctx, secret); !errors.Is(err, auth.ErrUnauthenticated) || p != (auth.Principal{}) {
			t.Errorf("%s: %+v %v", name, p, err)
		}
	}
	other := "tkr_" + strings.Repeat("A", 43)
	for name, secret := range map[string]string{
		"empty": "", "no prefix": got.Secret[4:], "short": got.Secret[:46], "long": got.Secret + "A",
		"bad character": got.Secret[:46] + "!", "trailing newline": got.Secret + "\n", "unknown": other,
	} {
		refused(name, secret)
	}
	state := func(name, change, undo string) {
		t.Helper()
		e.exec(change)
		refused(name, got.Secret)
		e.exec(undo)
		if _, err := e.svc.Authenticate(ctx, got.Secret); err != nil {
			t.Fatalf("%s undone: %v", name, err)
		}
	}
	state("revoked", "UPDATE api_tokens SET revoked_at = created_at", "UPDATE api_tokens SET revoked_at = NULL")
	state("disabled user", "UPDATE users SET disabled_at = created_at WHERE username = 'alice'", "UPDATE users SET disabled_at = NULL")
	state("removed membership", "UPDATE organization_memberships SET removed_at = created_at", "UPDATE organization_memberships SET removed_at = NULL")
	e.now = e.now.Add(90*24*time.Hour - time.Millisecond)
	if _, err := e.svc.Authenticate(ctx, got.Secret); err != nil {
		t.Fatal(err)
	}
	e.now = e.now.Add(time.Millisecond)
	refused("expired", got.Secret)
}
