// Package auth hashes passwords, rate-limits logins and manages sessions.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// HashParams are the Argon2id cost parameters. MemoryKiB is in KiB.
type HashParams struct {
	Time      uint32
	MemoryKiB uint32
	Threads   uint8
}

// DefaultHashParams are RFC 9106's second recommended option.
var DefaultHashParams = HashParams{Time: 3, MemoryKiB: 64 * 1024, Threads: 4}

const (
	saltLen = 16
	keyLen  = 32

	maxMemoryKiB = 1048576
	maxTime      = 10
	maxThreads   = 16
)

var (
	paramsMu sync.RWMutex
	current  = DefaultHashParams
)

// SetHashParams replaces the cost used for new hashes, for tests. Call the
// returned function to restore the previous value.
func SetHashParams(p HashParams) (restore func()) {
	paramsMu.Lock()
	previous := current
	current = p
	paramsMu.Unlock()
	return func() {
		paramsMu.Lock()
		current = previous
		paramsMu.Unlock()
	}
}

func hashParams() HashParams {
	paramsMu.RLock()
	defer paramsMu.RUnlock()
	return current
}

// Password validation errors. Their text is shown to the operator.
var (
	ErrPasswordUTF8  = errors.New("password must be valid UTF-8")
	ErrPasswordShort = errors.New("password must be at least 12 characters")
	ErrPasswordLong  = errors.New("password must be at most 256 bytes")
	errInvalidHash   = errors.New("auth: invalid password hash")
)

// ValidatePassword enforces valid UTF-8, at least 12 characters (runes) and
// at most 256 bytes.
func ValidatePassword(pw string) error {
	switch {
	case !utf8.ValidString(pw):
		return ErrPasswordUTF8
	case utf8.RuneCountInString(pw) < 12:
		return ErrPasswordShort
	case len(pw) > 256:
		return ErrPasswordLong
	}
	return nil
}

// HashPassword returns the PHC string of an Argon2id hash with a random salt.
func HashPassword(pw string) (string, error) {
	p := hashParams()
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: salt: %w", err)
	}
	key := argon2.IDKey([]byte(pw), salt, p.Time, p.MemoryKiB, p.Threads, keyLen)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, p.MemoryKiB, p.Time, p.Threads,
		enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// VerifyPassword checks pw against a PHC string in constant time. It reads
// the parameters from encoded and rejects out-of-range ones as invalid.
func VerifyPassword(encoded, pw string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return false, errInvalidHash
	}
	var m, t, p uint64
	fields := strings.Split(parts[3], ",")
	if len(fields) != 3 {
		return false, errInvalidHash
	}
	for i, want := range []string{"m=", "t=", "p="} {
		if !strings.HasPrefix(fields[i], want) {
			return false, errInvalidHash
		}
		n, err := strconv.ParseUint(strings.TrimPrefix(fields[i], want), 10, 32)
		if err != nil {
			return false, errInvalidHash
		}
		switch i {
		case 0:
			m = n
		case 1:
			t = n
		case 2:
			p = n
		}
	}
	if m == 0 || t == 0 || p == 0 || m > maxMemoryKiB || t > maxTime || p > maxThreads {
		return false, errInvalidHash
	}
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, errInvalidHash
	}
	want, err := enc.DecodeString(parts[5])
	if err != nil || len(want) < 4 || len(want) > 64 {
		return false, errInvalidHash
	}
	got := argon2.IDKey([]byte(pw), salt, uint32(t), uint32(m), uint8(p), uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
