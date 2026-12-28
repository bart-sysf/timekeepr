package auth

import (
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestMain(m *testing.M) {
	// Cheap hashing for every test except TestDefaultHashParams.
	SetHashParams(HashParams{Time: 1, MemoryKiB: 64, Threads: 1})
	m.Run()
}

func TestDefaultHashParams(t *testing.T) {
	if DefaultHashParams != (HashParams{Time: 3, MemoryKiB: 65536, Threads: 4}) {
		t.Fatalf("got %+v", DefaultHashParams)
	}
	restore := SetHashParams(DefaultHashParams)
	defer restore()
	h, err := HashPassword("correct-horse-example-1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("got %q", h)
	}
	if ok, err := VerifyPassword(h, "correct-horse-example-1"); !ok || err != nil {
		t.Fatalf("verify: %v %v", ok, err)
	}
}

func TestHashAndVerify(t *testing.T) {
	h, err := HashPassword("correct-horse-example-1")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(h, "$")
	if len(parts) != 6 || strings.ContainsAny(parts[4]+parts[5], "=") || len(parts[4]) != 22 || len(parts[5]) != 43 {
		t.Fatalf("not PHC with 16-byte salt and 32-byte key unpadded: %q", h)
	}
	if ok, err := VerifyPassword(h, "correct-horse-example-1"); !ok || err != nil {
		t.Fatalf("right password: %v %v", ok, err)
	}
	if ok, err := VerifyPassword(h, "correct-horse-example-2"); ok || err != nil {
		t.Fatalf("wrong password: %v %v", ok, err)
	}
	h2, _ := HashPassword("correct-horse-example-1")
	if h == h2 {
		t.Fatal("salts repeat")
	}
}

func TestVerifyRejectsOutOfRangeAndMalformedHashes(t *testing.T) {
	salt, key := "c2FsdHNhbHRzYWx0c2FsdA", "a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2U"
	for _, h := range []string{
		"", "plain", "$argon2i$v=19$m=64,t=1,p=1$" + salt + "$" + key,
		"$argon2id$v=18$m=64,t=1,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=1048577,t=1,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=11,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=1,p=17$" + salt + "$" + key,
		"$argon2id$v=19$m=0,t=1,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=0,p=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=1,p=0$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=1$" + salt + "$" + key,
		"$argon2id$v=19$m=64,t=1,p=1$!!!$" + key,
		"$argon2id$v=19$m=64,t=1,p=1$" + salt + "$",
	} {
		if ok, err := VerifyPassword(h, "x"); ok || err == nil {
			t.Errorf("%q: got %v, %v", h, ok, err)
		}
	}
}

func TestValidatePassword(t *testing.T) {
	for _, tc := range []struct {
		pw   string
		want error
	}{
		{"correct-horse-example-1", nil},
		{"élève-élève-", nil}, // 12 runes, more than 12 bytes
		{"short", ErrPasswordShort},
		{"elevenchars", ErrPasswordShort},
		{string([]byte{0xff, 0xfe}) + "abcdefghijkl", ErrPasswordUTF8},
		{strings.Repeat("a", 257), ErrPasswordLong},
		{strings.Repeat("a", 256), nil},
		{strings.Repeat("é", 129), ErrPasswordLong},
	} {
		if got := ValidatePassword(tc.pw); got != tc.want {
			t.Errorf("%q (%d runes): got %v, want %v", tc.pw, utf8.RuneCountInString(tc.pw), got, tc.want)
		}
	}
}

func TestUsernames(t *testing.T) {
	if got := CanonicalUsername("  Alice "); got != "alice" {
		t.Fatal(got)
	}
	for in, want := range map[string]bool{"alice": true, "a1": true, "al.ice_-9": true, "a": false, "-alice": false,
		".alice": false, "Alice": false, "al ice": false, "ålice": false, strings.Repeat("a", 64): true, strings.Repeat("a", 65): false} {
		if got := ValidUsername(in); got != want {
			t.Errorf("%q: got %v want %v", in, got, want)
		}
	}
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newClock() *clock { return &clock{t: time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)} }

func TestLimiterIPWindow(t *testing.T) {
	c := newClock()
	l := NewLimiter(c.now)
	for i := range 20 {
		if ok, _ := l.Attempt("203.0.113.1", ""); !ok {
			t.Fatalf("attempt %d blocked", i+1)
		}
	}
	c.advance(14*time.Minute + 30*time.Second)
	ok, retry := l.Attempt("203.0.113.1", "")
	if ok || retry != 30*time.Second {
		t.Fatalf("got %v %v", ok, retry)
	}
	if ok, _ := l.Attempt("203.0.113.2", ""); !ok {
		t.Fatal("another IP is blocked")
	}
	c.advance(31 * time.Second)
	if ok, _ := l.Attempt("203.0.113.1", ""); !ok {
		t.Fatal("window did not reset")
	}
}

func fail(t *testing.T, l *Limiter, n int, address, name string) {
	t.Helper()
	for i := range n {
		if ok, _ := l.Attempt(address, name); !ok {
			t.Fatalf("attempt %d from %s for %s refused", i+1, address, name)
		}
	}
}

func TestLimiterWorkedExample(t *testing.T) {
	c := newClock()
	l := NewLimiter(c.now)
	fail(t, l, 5, "203.0.113.1", "alice")
	if ok, retry := l.Attempt("203.0.113.1", "alice"); ok || retry != 15*time.Minute {
		t.Fatalf("sixth attempt: %v %v", ok, retry)
	}
	fail(t, l, 1, "203.0.113.2", "alice")
	l.Succeeded("203.0.113.2", "alice")
	fail(t, l, 1, "203.0.113.1", "bob")
	l.Succeeded("203.0.113.1", "bob")
	c.advance(15 * time.Minute)
	fail(t, l, 1, "203.0.113.1", "alice")
}

func TestLimiterUsernameFailures(t *testing.T) {
	c := newClock()
	l := NewLimiter(c.now)
	for i := range 20 {
		fail(t, l, 5, "203.0.113."+strconv.Itoa(i+1), "alice")
	}
	if ok, retry := l.Attempt("198.51.100.1", "alice"); ok || retry != 15*time.Minute {
		t.Fatalf("address 21: %v %v", ok, retry)
	}
	if w := l.names.m["alice"]; w.count != 100 {
		t.Fatalf("a refused attempt was counted: %d", w.count)
	}
	fail(t, l, 1, "198.51.100.1", "bob")
	c.advance(15 * time.Minute)
	fail(t, l, 1, "198.51.100.1", "alice")
}

func TestLimiterSuccess(t *testing.T) {
	c := newClock()
	l := NewLimiter(c.now)
	for i := range 99 {
		fail(t, l, 1, "203.0.113."+strconv.Itoa(i/5+1), "alice")
	}
	fail(t, l, 1, "198.51.100.1", "alice")
	l.Succeeded("198.51.100.1", "alice")
	if w := l.names.m["alice"]; w.count != 99 {
		t.Fatalf("count %d, want 99", w.count)
	}
	// A success clears the count of the address and the name together.
	fail(t, l, 4, "203.0.113.50", "bob")
	fail(t, l, 1, "203.0.113.50", "bob")
	l.Succeeded("203.0.113.50", "bob")
	fail(t, l, 5, "203.0.113.50", "bob")
}

func TestLimiterRefusedAttemptsDoNotCount(t *testing.T) {
	c := newClock()
	l := NewLimiter(c.now)
	fail(t, l, 5, "203.0.113.1", "alice")
	l.Attempt("203.0.113.1", "alice")
	if n := l.names.m["alice"].count; n != 5 {
		t.Fatalf("names %d", n)
	}
	if n := l.pairs.m["203.0.113.1 alice"].count; n != 5 {
		t.Fatalf("pairs %d", n)
	}
}

func TestLimiterBoundsItsMaps(t *testing.T) {
	c := newClock()
	l := NewLimiter(c.now)
	for i := range maxLimiterKeys + 500 {
		l.Attempt(strconv.Itoa(i), "x"+strconv.Itoa(i))
		c.advance(time.Millisecond)
	}
	for name, m := range map[string]int{"ips": len(l.ips.m), "pairs": len(l.pairs.m), "names": len(l.names.m)} {
		if m > maxLimiterKeys {
			t.Fatalf("%s: %d keys", name, m)
		}
	}
}

func TestFullLimiterForgetsTheLowestCountFirst(t *testing.T) {
	c := newClock()
	cnt := newCounter(c.now, limiterWindow)
	cnt.touch("three").count = 3
	c.advance(time.Second)
	cnt.touch("older-one").count = 1
	c.advance(time.Second)
	cnt.touch("newer-one").count = 1
	for i := range maxLimiterKeys - 3 {
		cnt.touch(strconv.Itoa(i)).count = 2
	}
	cnt.touch("extra")
	if cnt.m["three"] == nil || cnt.m["older-one"] != nil || cnt.m["newer-one"] == nil || len(cnt.m) != maxLimiterKeys {
		t.Fatalf("kept three=%v older=%v newer=%v of %d", cnt.m["three"] != nil, cnt.m["older-one"] != nil, cnt.m["newer-one"] != nil, len(cnt.m))
	}
}

func TestClientKey(t *testing.T) {
	for peer, want := range map[string]string{
		"203.0.113.9:1":          "203.0.113.9",
		"[2001:db8:1:2::1]:1":    "2001:db8:1:2::/64",
		"[2001:db8:1:2:3::9]:1":  "2001:db8:1:2::/64",
		"[2001:db8:1:3::1]:1":    "2001:db8:1:3::/64",
		"[fd00:1:2:3::1]:1":      "fd00:1:2:3::1",
		"[fe80::1]:1":            "fe80::1",
		"[::ffff:203.0.113.9]:1": "203.0.113.9",
		"nonsense":               "invalid IP",
	} {
		if got := ClientKey(&http.Request{RemoteAddr: peer, Header: http.Header{}}, nil); got != want {
			t.Errorf("%s: got %s, want %s", peer, got, want)
		}
	}
}

func TestClientIP(t *testing.T) {
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	req := func(peer string, xff ...string) *http.Request {
		r := &http.Request{RemoteAddr: peer, Header: http.Header{}}
		for _, v := range xff {
			r.Header.Add("X-Forwarded-For", v)
		}
		return r
	}
	for _, tc := range []struct {
		name string
		r    *http.Request
		want string
	}{
		{"untrusted peer ignores header", req("203.0.113.9:1234", "198.51.100.1"), "203.0.113.9"},
		{"trusted peer, no header", req("10.0.0.2:80"), "10.0.0.2"},
		{"rightmost untrusted entry", req("10.0.0.2:80", "198.51.100.7, 198.51.100.1, 10.0.0.5"), "198.51.100.1"},
		{"all trusted gives leftmost", req("10.0.0.2:80", "10.1.1.1, 10.0.0.5"), "10.1.1.1"},
		{"split headers", req("10.0.0.2:80", "198.51.100.1", "10.0.0.5"), "198.51.100.1"},
		{"garbage entry falls back to peer", req("10.0.0.2:80", "garbage"), "10.0.0.2"},
		{"ipv6 peer", req("[2001:db8::1]:443"), "2001:db8::1"},
		{"mapped ipv4", req("[::ffff:203.0.113.9]:443"), "203.0.113.9"},
	} {
		if got := ClientIP(tc.r, trusted).String(); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func BenchmarkHashPassword(b *testing.B) {
	restore := SetHashParams(DefaultHashParams)
	defer restore()
	for range b.N {
		if _, err := HashPassword("correct-horse-example-1"); err != nil {
			b.Fatal(err)
		}
	}
}
