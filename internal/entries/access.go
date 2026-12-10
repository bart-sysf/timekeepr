package entries

import "github.com/bart-sysf/timekeepr/internal/catalog"

// Access limits what a read returns. The zero value reads every member's
// entries; with an OwnerID only that user's exist.
type Access struct{ OwnerID string }

func (a Access) allows(userID string) bool { return a.OwnerID == "" || a.OwnerID == userID }

// user narrows a user filter to what a may read.
func (a Access) user(userID string) (string, error) {
	switch {
	case a.OwnerID == "":
		return userID, nil
	case userID == "" || userID == a.OwnerID:
		return a.OwnerID, nil
	}
	return "", ErrForbidden
}

// A write through an API token is always the owner's own work.

// ownUser refuses a token that names another user in a create or PATCH.
func ownUser(a catalog.Actor, userID catalog.Opt[string]) error {
	if a.TokenID != "" && given(userID) && userID.Value != a.UserID {
		return ErrForbidden
	}
	return nil
}

// ownEntry refuses a token that changes another user's stored entry. A token
// that cannot read it learns nothing about it.
func ownEntry(a catalog.Actor, storedUserID string) error {
	switch {
	case a.TokenID == "" || storedUserID == a.UserID:
		return nil
	case !a.ReadAll:
		return ErrNotFound
	}
	return ErrForbidden
}
