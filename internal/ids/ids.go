// Package ids generates and validates record identifiers: lowercase UUIDv7 text.
package ids

import "github.com/google/uuid"

// New returns a new UUIDv7 as lowercase canonical text. It panics only if the
// system random source fails.
func New() string {
	id, err := uuid.NewV7()
	if err != nil {
		panic("ids: random source failed: " + err.Error())
	}
	return id.String()
}

// Valid reports whether s is a lowercase canonical UUID (36 characters).
func Valid(s string) bool {
	if len(s) != 36 {
		return false
	}
	id, err := uuid.Parse(s)
	return err == nil && id.String() == s
}
