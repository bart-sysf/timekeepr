package auth

import (
	"regexp"
	"strings"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,63}$`)

// CanonicalUsername trims and lowercases a username.
func CanonicalUsername(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// ValidUsername reports whether a canonical username is allowed.
func ValidUsername(canonical string) bool { return usernamePattern.MatchString(canonical) }
