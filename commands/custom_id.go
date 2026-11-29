package commands

import (
	"strings"

	"github.com/google/uuid"
)

// joinCustomID builds a modal or button custom ID that carries an argument,
// e.g. "edit-quote-modal:<quote id>".
func joinCustomID(prefix, arg string) string {
	return prefix + ":" + arg
}

// SplitCustomID splits a custom ID made by joinCustomID. IDs without an
// argument return arg "".
func SplitCustomID(customID string) (prefix, arg string) {
	prefix, arg, _ = strings.Cut(customID, ":")
	return prefix, arg
}

// parseQuoteID parses a user-supplied quote ID, ignoring surrounding spaces.
func parseQuoteID(s string) (uuid.UUID, bool) {
	id, err := uuid.Parse(strings.TrimSpace(s))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, false
	}
	return id, true
}
