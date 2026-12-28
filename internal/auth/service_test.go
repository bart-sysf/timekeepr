package auth

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
)

const pw = "correct-horse-example-1"

type fixture struct {
	t   *testing.T
	db  *database.DB
	svc *Service
	clk *clock
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, err := database.Open(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	clk := newClock()
	svc := NewService(db, 720*time.Hour, 168*time.Hour)
	svc.Now = clk.now
	svc.Limiter = NewLimiter(clk.now)
	return &fixture{t: t, db: db, svc: svc, clk: clk}
}

func (f *fixture) user(name string, hash *string, disabled bool) string {
	f.t.Helper()
	id := "user-" + name
	p := dbq.CreateUserParams{ID: id, Username: name, DisplayName: strings.ToUpper(name[:1]) + name[1:] + " Example",
		CreatedAt: stamp(f.clk.now()), UpdatedAt: stamp(f.clk.now())}
	if hash != nil {
		p.PasswordHash = sql.NullString{String: *hash, Valid: true}
	}
	if err := f.db.Queries().CreateUser(context.Background(), p); err != nil {
		f.t.Fatal(err)
	}
	if disabled {
		if err := f.db.Queries().SetDisabledAt(context.Background(), dbq.SetDisabledAtParams{DisabledAt: nullStr(stamp(f.clk.now())), UpdatedAt: "x", ID: id}); err != nil {
			f.t.Fatal(err)
		}
	}
	return id
}

func (f *fixture) hash() *string {
	h, err := HashPassword(pw)
	if err != nil {
		f.t.Fatal(err)
	}
	return &h
}

func (f *fixture) login(name, password string) (string, Me, error) {
	token, me, _, err := f.svc.Login(context.Background(), name, password, "203.0.113.1", "")
	return token, me, err
}

type auditRow struct{ actorKind, actorUser, source, action, resourceType, resourceID, changes string }

func (f *fixture) audit() []auditRow {
	f.t.Helper()
	rows, err := f.db.SQL().Query(`SELECT actor_kind, coalesce(actor_user_id,''), source, action, resource_type, coalesce(resource_id,''),
		coalesce(changes,''), coalesce(organization_id,'') FROM audit_events ORDER BY occurred_at, rowid`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []auditRow
	for rows.Next() {
		var r auditRow
		var org string
		if err := rows.Scan(&r.actorKind, &r.actorUser, &r.source, &r.action, &r.resourceType, &r.resourceID, &r.changes, &org); err != nil {
			f.t.Fatal(err)
		}
		if org != "" {
			f.t.Errorf("auth event %s has an organization_id", r.action)
		}
		out = append(out, r)
	}
	return out
}

func TestLoginSuccess(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	token, me, expires, err := f.svc.Login(context.Background(), "  Alice ", pw, "203.0.113.1", "")
	if err != nil {
		t.Fatal(err)
	}
	if me.Username != "alice" || me.DisplayName != "Alice Example" || me.Preferences.Language != nil || len(token) != 43 {
		t.Fatalf("%+v %q", me, token)
	}
	if !expires.Equal(f.clk.now().Add(720 * time.Hour)) {
		t.Fatalf("expires %v", expires)
	}
	p, err := f.svc.Authenticate(context.Background(), token)
	if err != nil || p.UserID != "user-alice" || p.Username != "alice" {
		t.Fatalf("%+v %v", p, err)
	}
	// Only the digest is stored.
	var stored string
	if err := f.db.SQL().QueryRow("SELECT token_digest FROM sessions").Scan(&stored); err != nil || stored == token || len(stored) != 64 {
		t.Fatalf("stored %q %v", stored, err)
	}
	log := f.audit()
	if len(log) != 1 || log[0].action != "session.login_succeeded" || log[0].actorKind != "user" || log[0].actorUser != "user-alice" ||
		log[0].source != "ui" || log[0].resourceType != "session" || log[0].resourceID != p.SessionID || log[0].changes != "" {
		t.Fatalf("%+v", log)
	}
	if strings.Contains(log[0].resourceID, token) {
		t.Fatal("audit leaks the token")
	}
}

func TestLoginFailuresAreIndistinguishableAndAudited(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	f.user("bob", f.hash(), true)
	f.user("carol", nil, false)
	cases := []struct{ name, password, reason, resource string }{
		{"alice", "wrong-password-123", "invalid_credentials", "user-alice"},
		{"nobody", pw, "invalid_credentials", ""},
		{"bob", pw, "disabled", "user-bob"},
		{"bob", "wrong-password-123", "invalid_credentials", "user-bob"},
		{"carol", pw, "no_password", "user-carol"},
	}
	for _, tc := range cases {
		if _, _, err := f.login(tc.name, tc.password); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("%s: got %v", tc.name, err)
		}
	}
	log := f.audit()
	if len(log) != len(cases) {
		t.Fatalf("%d events", len(log))
	}
	for i, tc := range cases {
		r := log[i]
		if r.action != "session.login_failed" || r.actorKind != "anonymous" || r.actorUser != "" || r.source != "ui" ||
			r.resourceType != "user" || r.resourceID != tc.resource || r.changes != `{"reason":"`+tc.reason+`"}` {
			t.Errorf("%s: %+v", tc.name, r)
		}
	}
	var sessions int
	if err := f.db.SQL().QueryRow("SELECT count(*) FROM sessions").Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sessions %d %v", sessions, err)
	}
}

func TestEveryFailureVerifiesOneHash(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	f.user("carol", nil, false)
	// A stored hash that cannot verify still fails the same way.
	bad := "$argon2id$v=19$m=64,t=1,p=1$bad"
	f.user("dave", &bad, false)
	for _, name := range []string{"nobody", "carol", "dave"} {
		if _, _, err := f.login(name, pw); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if f.svc.dummy() == "" {
		t.Fatal("no dummy hash")
	}
}

func TestSuccessfulLoginRevokesThePresentedSessionAndPrunes(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	ctx := context.Background()
	first, _, _ := f.login("alice", pw)
	f.clk.advance(time.Minute)
	second, _, _, err := f.svc.Login(ctx, "alice", pw, "203.0.113.1", first)
	if err != nil || second == first {
		t.Fatalf("%v", err)
	}
	if _, err := f.svc.Authenticate(ctx, first); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("old session still valid: %v", err)
	}
	if _, err := f.svc.Authenticate(ctx, second); err != nil {
		t.Fatal(err)
	}
	// A revoked session older than 30 days and an expired one are deleted by the next login.
	f.clk.advance(31 * 24 * time.Hour)
	if _, _, _, err := f.svc.Login(ctx, "alice", pw, "203.0.113.1", ""); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := f.db.SQL().QueryRow("SELECT count(*) FROM sessions").Scan(&n); err != nil || n != 1 {
		// The first was revoked over 30 days ago and the second has expired; only the new one is left.
		t.Fatalf("sessions %d %v", n, err)
	}
	f.clk.advance(720*time.Hour + time.Minute)
	if _, _, _, err := f.svc.Login(ctx, "alice", pw, "203.0.113.1", ""); err != nil {
		t.Fatal(err)
	}
	if err := f.db.SQL().QueryRow("SELECT count(*) FROM sessions").Scan(&n); err != nil || n != 1 {
		t.Fatalf("expired sessions kept: %d %v", n, err)
	}
}

func TestSessionLifetimes(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	ctx := context.Background()
	token, _, _ := f.login("alice", pw)

	f.clk.advance(167 * time.Hour)
	if _, err := f.svc.Authenticate(ctx, token); err != nil {
		t.Fatalf("167h idle: %v", err)
	}
	// The touch moved last_seen_at forward, so another 167h is still fine.
	f.clk.advance(167 * time.Hour)
	if _, err := f.svc.Authenticate(ctx, token); err != nil {
		t.Fatalf("touched: %v", err)
	}
	f.clk.advance(168 * time.Hour)
	if _, err := f.svc.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("idle timeout: %v", err)
	}

	token2, _, _ := f.login("alice", pw)
	for range 29 {
		f.clk.advance(24 * time.Hour)
		if _, err := f.svc.Authenticate(ctx, token2); err != nil {
			t.Fatalf("day: %v", err)
		}
	}
	f.clk.advance(24 * time.Hour) // exactly 30 days after creation
	if _, err := f.svc.Authenticate(ctx, token2); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("absolute lifetime: %v", err)
	}
}

func TestLastSeenIsTouchedAtMostHourly(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	ctx := context.Background()
	token, _, _ := f.login("alice", pw)
	seen := func() string {
		var s string
		if err := f.db.SQL().QueryRow("SELECT last_seen_at FROM sessions").Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	start := seen()
	f.clk.advance(59 * time.Minute)
	f.svc.Authenticate(ctx, token)
	if seen() != start {
		t.Fatal("touched within the hour")
	}
	f.clk.advance(time.Minute)
	f.svc.Authenticate(ctx, token)
	if seen() == start {
		t.Fatal("not touched after an hour")
	}
}

func TestDisabledUserAndBadTokensAreUnauthenticated(t *testing.T) {
	f := newFixture(t)
	id := f.user("alice", f.hash(), false)
	ctx := context.Background()
	token, _, _ := f.login("alice", pw)
	if err := f.db.Queries().SetDisabledAt(ctx, dbq.SetDisabledAtParams{DisabledAt: nullStr(stamp(f.clk.now())), UpdatedAt: "x", ID: id}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("disabled: %v", err)
	}
	for _, bad := range []string{"", "short", strings.Repeat("A", 43), strings.Repeat("!", 43), strings.Repeat("A", 44)} {
		if _, err := f.svc.Authenticate(ctx, bad); !errors.Is(err, ErrUnauthenticated) {
			t.Errorf("%q: %v", bad, err)
		}
	}
}

func TestLogout(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	ctx := context.Background()
	token, _, _ := f.login("alice", pw)
	if err := f.svc.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Authenticate(ctx, token); !errors.Is(err, ErrUnauthenticated) {
		t.Fatal("session survived logout")
	}
	// A second logout and a garbage token record nothing.
	if err := f.svc.Logout(ctx, token); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Logout(ctx, "garbage"); err != nil {
		t.Fatal(err)
	}
	log := f.audit()
	if len(log) != 2 || log[1].action != "session.logout" || log[1].actorUser != "user-alice" || log[1].resourceType != "session" {
		t.Fatalf("%+v", log)
	}
}

func TestRateLimits(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	f.user("bob", f.hash(), false)
	ctx := context.Background()
	for i := range 5 {
		if _, _, _, err := f.svc.Login(ctx, "alice", "wrong-password-123", "203.0.113.1", ""); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	events := len(f.audit())
	_, _, _, err := f.svc.Login(ctx, "alice", pw, "203.0.113.1", "")
	var limited ErrRateLimited
	if !errors.As(err, &limited) || limited.RetryAfter <= 0 || limited.RetryAfter > 15*time.Minute {
		t.Fatalf("got %v", err)
	}
	if len(f.audit()) != events {
		t.Fatal("a rate-limited attempt was audited")
	}
	// Unknown usernames are counted too.
	for range 5 {
		f.svc.Login(ctx, "ghost", "x", "203.0.113.2", "")
	}
	if _, _, _, err := f.svc.Login(ctx, "ghost", "x", "203.0.113.2", ""); !errors.As(err, &limited) {
		t.Fatalf("unknown user not limited: %v", err)
	}
	// A success clears the username's failures.
	f.clk.advance(15 * time.Minute)
	for range 3 {
		f.svc.Login(ctx, "bob", "wrong-password-123", "203.0.113.3", "")
	}
	if _, _, _, err := f.svc.Login(ctx, "bob", pw, "203.0.113.3", ""); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		f.svc.Login(ctx, "bob", "wrong-password-123", "203.0.113.3", "")
	}
	if _, _, _, err := f.svc.Login(ctx, "bob", pw, "203.0.113.3", ""); err != nil {
		t.Fatalf("failures were not reset by the success: %v", err)
	}
	// The per-IP limit blocks before any hashing or lookup.
	for range 20 {
		f.svc.Login(ctx, "nobody", "x", "198.51.100.9", "")
	}
	if _, _, _, err := f.svc.Login(ctx, "alice", pw, "198.51.100.9", ""); !errors.As(err, &limited) {
		t.Fatalf("ip limit: %v", err)
	}
}

func TestLoginHonoursCancellationWhileWaitingForAHash(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	f.svc.hashSem <- struct{}{}
	f.svc.hashSem <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := f.svc.Login(ctx, "alice", pw, "203.0.113.1", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

func TestPreferences(t *testing.T) {
	f := newFixture(t)
	id := f.user("alice", f.hash(), false)
	ctx := context.Background()
	str := func(s string) *string { return &s }
	got, err := f.svc.UpdatePreferences(ctx, id, PreferencesPatch{Language: Optional{Set: true, Value: str("nl")}})
	if err != nil || got.Language == nil || *got.Language != "nl" || got.Theme != nil {
		t.Fatalf("%+v %v", got, err)
	}
	got, _ = f.svc.UpdatePreferences(ctx, id, PreferencesPatch{Theme: Optional{Set: true, Value: str("dark")}})
	if *got.Language != "nl" || *got.Theme != "dark" {
		t.Fatalf("omitted field changed: %+v", got)
	}
	got, _ = f.svc.UpdatePreferences(ctx, id, PreferencesPatch{Language: Optional{Set: true}})
	if got.Language != nil || *got.Theme != "dark" {
		t.Fatalf("null did not clear: %+v", got)
	}
	read, _ := f.svc.Preferences(ctx, id)
	if read.Language != nil || read.Theme == nil || *read.Theme != *got.Theme {
		t.Fatalf("%+v vs %+v", read, got)
	}
}

func (f *fixture) loginFrom(ip, name, password string) error {
	_, _, _, err := f.svc.Login(context.Background(), name, password, ip, "")
	return err
}

func TestLoginWorkedExample(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	f.user("bob", f.hash(), false)
	for range 5 {
		if err := f.loginFrom("203.0.113.1", "alice", "wrong-password-123"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatal(err)
		}
	}
	var limited ErrRateLimited
	if err := f.loginFrom("203.0.113.1", "alice", pw); !errors.As(err, &limited) {
		t.Fatalf("got %v", err)
	}
	if err := f.loginFrom("203.0.113.2", "alice", pw); err != nil {
		t.Fatalf("another address: %v", err)
	}
	if err := f.loginFrom("203.0.113.1", "bob", pw); err != nil {
		t.Fatalf("another name: %v", err)
	}
	f.clk.advance(15 * time.Minute)
	if err := f.loginFrom("203.0.113.1", "alice", pw); err != nil {
		t.Fatalf("after the window: %v", err)
	}
}

func TestLoginLimitPerNameOverAllAddresses(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	for i := range 100 {
		ip := "203.0.113." + strconv.Itoa(i/5+1)
		if err := f.loginFrom(ip, "alice", "wrong-password-123"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("failure %d: %v", i+1, err)
		}
	}
	var limited ErrRateLimited
	if err := f.loginFrom("198.51.100.21", "alice", pw); !errors.As(err, &limited) {
		t.Fatalf("got %v", err)
	}
}

func TestLoginSuccessTakesBackOnlyItsOwnAttempt(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	for i := range 99 {
		f.loginFrom("203.0.113."+strconv.Itoa(i/5+1), "alice", "wrong-password-123")
	}
	if err := f.loginFrom("198.51.100.1", "alice", pw); err != nil {
		t.Fatal(err)
	}
	if n := f.svc.Limiter.names.m["alice"].count; n != 99 {
		t.Fatalf("count %d, want 99", n)
	}
}

func TestLoginAttemptsAtTheSameTime(t *testing.T) {
	f := newFixture(t)
	f.user("alice", f.hash(), false)
	errs := make(chan error, 12)
	start := make(chan struct{})
	for range 12 {
		go func() {
			<-start
			errs <- f.loginFrom("203.0.113.1", "alice", "wrong-password-123")
		}()
	}
	close(start)
	var invalid, limited int
	for range 12 {
		err := <-errs
		var rl ErrRateLimited
		switch {
		case errors.Is(err, ErrInvalidCredentials):
			invalid++
		case errors.As(err, &rl):
			limited++
		default:
			t.Fatal(err)
		}
	}
	if invalid != 5 || limited != 7 {
		t.Fatalf("%d invalid, %d limited", invalid, limited)
	}
}

func TestLoginWithANameThatCannotBeAUsername(t *testing.T) {
	f := newFixture(t)
	// Both places for a hash are taken: these names need none.
	f.svc.hashSem <- struct{}{}
	f.svc.hashSem <- struct{}{}
	names := []string{"a", strings.Repeat("a", 65), "al ice", ".alice"}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for i, name := range names {
		_, _, _, err := f.svc.Login(ctx, name, pw, "203.0.113.1", "")
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("%q: %v", name, err)
		}
		if log := f.audit(); len(log) != i+1 || log[i].action != "session.login_failed" || log[i].resourceID != "" ||
			log[i].changes != `{"reason":"invalid_credentials"}` {
			t.Fatalf("%q: %+v", name, log)
		}
	}
	if len(f.svc.Limiter.pairs.m) != 0 || len(f.svc.Limiter.names.m) != 0 {
		t.Fatal("a name was kept")
	}
	<-f.svc.hashSem
	<-f.svc.hashSem
	if err := f.loginFrom("203.0.113.1", strings.Repeat("a", 64), pw); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatal(err)
	}
	if len(f.svc.Limiter.pairs.m) != 1 || len(f.svc.Limiter.names.m) != 1 {
		t.Fatal("an unknown name was not counted")
	}
}
