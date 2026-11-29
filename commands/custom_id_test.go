package commands

import (
	"testing"

	"github.com/google/uuid"
)

func TestSplitCustomID(t *testing.T) {
	if p, a := SplitCustomID("edit-quote-modal:abc"); p != "edit-quote-modal" || a != "abc" {
		t.Errorf("with arg: got (%q, %q)", p, a)
	}
	if p, a := SplitCustomID("add-quote-modal"); p != "add-quote-modal" || a != "" {
		t.Errorf("without arg: got (%q, %q)", p, a)
	}
	if p, a := SplitCustomID(joinCustomID("x", "y")); p != "x" || a != "y" {
		t.Errorf("round trip: got (%q, %q)", p, a)
	}
}

func TestParseQuoteID(t *testing.T) {
	id := uuid.New()
	if got, ok := parseQuoteID(" " + id.String() + " "); !ok || got != id {
		t.Errorf("valid id with spaces: got (%v, %v)", got, ok)
	}
	for _, bad := range []string{"nope", "", "00000000-0000-0000-0000-000000000000"} {
		if _, ok := parseQuoteID(bad); ok {
			t.Errorf("parseQuoteID(%q) should fail", bad)
		}
	}
}
