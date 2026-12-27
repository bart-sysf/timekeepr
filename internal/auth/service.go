package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/bart-sysf/timekeepr/internal/audit"
	"github.com/bart-sysf/timekeepr/internal/database"
	"github.com/bart-sysf/timekeepr/internal/database/dbq"
	"github.com/bart-sysf/timekeepr/internal/ids"
)

const (
	touchInterval   = time.Hour
	revokedKeepTime = 30 * 24 * time.Hour
	maxHashes       = 2
	tokenBytes      = 32
)

// Errors returned by the service.
var (
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrUnauthenticated    = errors.New("auth: unauthenticated")
)

// ErrRateLimited means a login limit was reached; retry after RetryAfter.
type ErrRateLimited struct{ RetryAfter time.Duration }

func (e ErrRateLimited) Error() string { return "auth: too many login attempts" }

// Preferences are a user's stored interface choices; nil means unset.
type Preferences struct {
	Language *string `json:"language"`
	Theme    *string `json:"theme"`
}

// Me is the signed-in user as the API shows it.
type Me struct {
	ID          string      `json:"id"`
	Username    string      `json:"username"`
	DisplayName string      `json:"display_name"`
	Preferences Preferences `json:"preferences"`
}

// Principal identifies the caller of an authenticated request: a browser
// session, or an API token bound to one organization.
type Principal struct {
	UserID      string
	Username    string
	DisplayName string
	SessionID   string

	TokenID    string // empty for a session
	TokenOrgID string // the only organization the token works in
	Preset     string
}

// IsToken reports whether the caller authenticated with an API token.
func (p Principal) IsToken() bool { return p.TokenID != "" }

// Source is how the caller's changes are recorded.
func (p Principal) Source() string {
	if p.IsToken() {
		return audit.SourceAPI
	}
	return audit.SourceUI
}

// Optional is a patch value: unset leaves the field alone, Set with a nil
// Value clears it.
type Optional struct {
	Set   bool
	Value *string
}

// PreferencesPatch is a partial update of Preferences.
type PreferencesPatch struct{ Language, Theme Optional }

// ValidLanguage and ValidTheme report whether a preference value is allowed.
func ValidLanguage(v string) bool { return v == "en" || v == "nl" }
func ValidTheme(v string) bool    { return v == "system" || v == "light" || v == "dark" }

// Service authenticates users and manages their sessions.
type Service struct {
	DB          *database.DB
	Now         func() time.Time
	MaxAge      time.Duration
	IdleTimeout time.Duration
	Limiter     *Limiter

	hashSem   chan struct{}
	dummyOnce sync.Once
	dummyHash string
}

// NewService returns a service with the real clock and an empty limiter.
func NewService(db *database.DB, maxAge, idle time.Duration) *Service {
	return &Service{DB: db, Now: time.Now, MaxAge: maxAge, IdleTimeout: idle,
		Limiter: NewLimiter(time.Now), hashSem: make(chan struct{}, maxHashes)}
}

func (s *Service) acquire(ctx context.Context) error {
	select {
	case s.hashSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Service) release() { <-s.hashSem }

func stamp(t time.Time) string { return t.UTC().Format(database.TimeLayout) }

func parseStamp(v string) time.Time {
	t, err := time.Parse(database.TimeLayout, v)
	if err != nil {
		return time.Time{}
	}
	return t
}

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func decodeToken(token string) ([]byte, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != tokenBytes {
		return nil, false
	}
	return raw, true
}

func prefsOf(u dbq.User) Preferences {
	var p Preferences
	if u.Language.Valid {
		p.Language = &u.Language.String
	}
	if u.Theme.Valid {
		p.Theme = &u.Theme.String
	}
	return p
}

// Login verifies the credentials and starts a session. It returns the new
// cookie token. presentedToken, if it names a session, is revoked.
func (s *Service) Login(ctx context.Context, username, password, ip, presentedToken string) (string, Me, time.Time, error) {
	canonical := CanonicalUsername(username)
	// A name that cannot be a username counts for the address only and is not kept.
	name := canonical
	if !ValidUsername(name) {
		name = ""
	}
	if ok, retry := s.Limiter.Attempt(ip, name); !ok {
		return "", Me{}, time.Time{}, ErrRateLimited{RetryAfter: retry}
	}
	if name == "" {
		return "", Me{}, time.Time{}, s.loginFailed(ctx, s.Now(), "invalid_credentials", nil)
	}
	if err := s.acquire(ctx); err != nil {
		return "", Me{}, time.Time{}, err
	}
	user, err := s.DB.Queries().GetUserByUsername(ctx, canonical)
	exists := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		s.release()
		return "", Me{}, time.Time{}, fmt.Errorf("auth: look up user: %w", err)
	}
	stored := s.dummy()
	if exists && user.PasswordHash.Valid {
		stored = user.PasswordHash.String
	}
	match, verr := VerifyPassword(stored, password)
	s.release()
	if verr != nil {
		match = false
	}
	now := s.Now()
	reason := "invalid_credentials"
	switch {
	case !exists:
	case !user.PasswordHash.Valid:
		reason = "no_password"
	case match && user.DisabledAt.Valid:
		reason = "disabled"
	}
	if !exists || !user.PasswordHash.Valid || !match || user.DisabledAt.Valid {
		var userID *string
		if exists {
			userID = &user.ID
		}
		return "", Me{}, time.Time{}, s.loginFailed(ctx, now, reason, userID)
	}
	s.Limiter.Succeeded(ip, name)

	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", Me{}, time.Time{}, fmt.Errorf("auth: token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	sessionID := ids.New()
	expires := now.Add(s.MaxAge)
	err = s.DB.Tx(ctx, func(q *dbq.Queries) error {
		if old, ok := decodeToken(presentedToken); ok {
			if _, err := q.RevokeSessionByDigest(ctx, dbq.RevokeSessionByDigestParams{RevokedAt: nullStr(stamp(now)), TokenDigest: digest(old)}); err != nil {
				return err
			}
		}
		if err := q.DeleteStaleSessions(ctx, dbq.DeleteStaleSessionsParams{Now: stamp(now), RevokedBefore: nullStr(stamp(now.Add(-revokedKeepTime)))}); err != nil {
			return err
		}
		if err := q.InsertSession(ctx, dbq.InsertSessionParams{ID: sessionID, TokenDigest: digest(raw), UserID: user.ID,
			CreatedAt: stamp(now), LastSeenAt: stamp(now), ExpiresAt: stamp(expires)}); err != nil {
			return err
		}
		return audit.Record(ctx, q, now, audit.Event{ActorKind: audit.ActorUser, ActorUserID: &user.ID, Source: audit.SourceUI,
			Action: audit.SessionLoginSucceeded, ResourceType: "session", ResourceID: &sessionID})
	})
	if err != nil {
		return "", Me{}, time.Time{}, fmt.Errorf("auth: start session: %w", err)
	}
	return token, Me{ID: user.ID, Username: user.Username, DisplayName: user.DisplayName, Preferences: prefsOf(user)}, expires, nil
}

// loginFailed audits a refused login and returns ErrInvalidCredentials, or the
// database error.
func (s *Service) loginFailed(ctx context.Context, now time.Time, reason string, userID *string) error {
	event := audit.Event{ActorKind: audit.ActorAnonymous, Source: audit.SourceUI, Action: audit.SessionLoginFailed,
		ResourceType: "user", ResourceID: userID, Changes: map[string]any{"reason": reason}}
	if err := s.DB.Tx(ctx, func(q *dbq.Queries) error { return audit.Record(ctx, q, now, event) }); err != nil {
		return err
	}
	return ErrInvalidCredentials
}

// dummy returns a valid hash that no password matches, so unknown users cost
// one verification like known ones.
func (s *Service) dummy() string {
	s.dummyOnce.Do(func() {
		h, err := HashPassword("timing-equalizer-not-a-real-password")
		if err != nil {
			h = ""
		}
		s.dummyHash = h
	})
	return s.dummyHash
}

// Authenticate resolves a cookie token to its principal, or ErrUnauthenticated.
func (s *Service) Authenticate(ctx context.Context, token string) (Principal, error) {
	raw, ok := decodeToken(token)
	if !ok {
		return Principal{}, ErrUnauthenticated
	}
	q := s.DB.Queries()
	row, err := q.GetSessionByDigest(ctx, digest(raw))
	if errors.Is(err, sql.ErrNoRows) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, fmt.Errorf("auth: look up session: %w", err)
	}
	now := s.Now()
	lastSeen := parseStamp(row.LastSeenAt)
	if row.RevokedAt.Valid || row.DisabledAt.Valid || !now.Before(parseStamp(row.ExpiresAt)) ||
		lastSeen.IsZero() || now.Sub(lastSeen) >= s.IdleTimeout {
		return Principal{}, ErrUnauthenticated
	}
	if now.Sub(lastSeen) >= touchInterval {
		// A failed touch only delays the idle clock; it never denies a valid session.
		_ = q.TouchSession(ctx, dbq.TouchSessionParams{LastSeenAt: stamp(now), ID: row.ID})
	}
	return Principal{UserID: row.UserID, Username: row.Username, DisplayName: row.DisplayName, SessionID: row.ID}, nil
}

// Logout revokes the presented session and audits it when it was valid. It
// is not an error to present no or an invalid session.
func (s *Service) Logout(ctx context.Context, token string) error {
	p, err := s.Authenticate(ctx, token)
	if errors.Is(err, ErrUnauthenticated) {
		return nil
	}
	if err != nil {
		return err
	}
	now := s.Now()
	return s.DB.Tx(ctx, func(q *dbq.Queries) error {
		if _, err := q.RevokeSession(ctx, dbq.RevokeSessionParams{RevokedAt: nullStr(stamp(now)), ID: p.SessionID}); err != nil {
			return err
		}
		return audit.Record(ctx, q, now, audit.Event{ActorKind: audit.ActorUser, ActorUserID: &p.UserID, Source: audit.SourceUI,
			Action: audit.SessionLogout, ResourceType: "session", ResourceID: &p.SessionID})
	})
}

// Me returns the user's API representation.
func (s *Service) Me(ctx context.Context, userID string) (Me, error) {
	u, err := s.DB.Queries().GetUserByID(ctx, userID)
	if err != nil {
		return Me{}, fmt.Errorf("auth: load user: %w", err)
	}
	return Me{ID: u.ID, Username: u.Username, DisplayName: u.DisplayName, Preferences: prefsOf(u)}, nil
}

// Preferences returns the user's stored preferences.
func (s *Service) Preferences(ctx context.Context, userID string) (Preferences, error) {
	m, err := s.Me(ctx, userID)
	return m.Preferences, err
}

// UpdatePreferences applies patch and returns the result. Values must already
// be validated with ValidLanguage and ValidTheme.
func (s *Service) UpdatePreferences(ctx context.Context, userID string, patch PreferencesPatch) (Preferences, error) {
	var out Preferences
	err := s.DB.Tx(ctx, func(q *dbq.Queries) error {
		u, err := q.GetUserByID(ctx, userID)
		if err != nil {
			return err
		}
		apply := func(cur sql.NullString, o Optional) sql.NullString {
			if !o.Set {
				return cur
			}
			if o.Value == nil {
				return sql.NullString{}
			}
			return nullStr(*o.Value)
		}
		u.Language, u.Theme = apply(u.Language, patch.Language), apply(u.Theme, patch.Theme)
		if err := q.SetPreferences(ctx, dbq.SetPreferencesParams{Language: u.Language, Theme: u.Theme, UpdatedAt: stamp(s.Now()), ID: userID}); err != nil {
			return err
		}
		out = prefsOf(u)
		return nil
	})
	return out, err
}

type principalKey struct{}

// WithPrincipal returns ctx carrying p.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the authenticated principal of ctx.
func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
