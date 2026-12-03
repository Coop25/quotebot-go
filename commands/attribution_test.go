package commands

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Coop25/quotebot-go/accessors/postgres"
	"github.com/google/uuid"
)

func TestParseSaidOn(t *testing.T) {
	tests := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"2020", "2020", true},
		{" 3/2020 ", "2020-03", true},
		{"03/2020", "2020-03", true},
		{"3-2020", "2020-03", true},
		{"3/14/2020", "2020-03-14", true},
		{"03/04/2020", "2020-03-04", true},
		{"12-3-2026", "2026-12-03", true},
		{"2/29/2020", "2020-02-29", true},
		{"March 2020", "2020-03", true},
		{"mar 2020", "2020-03", true},
		{"March 14, 2020", "2020-03-14", true},
		{"Mar 14 2020", "2020-03-14", true},
		{"march  14,  2020", "2020-03-14", true},
		// Year-first can't be misread, so it still works.
		{"2020-03", "2020-03", true},
		{"2020-03-14", "2020-03-14", true},
		{"", "", true},
		{"   ", "", true},
		{"13/2020", "", false},
		{"14/3/2020", "", false},
		{"2/30/2020", "", false},
		{"2/29/2021", "", false},
		{"3/14/20", "", false},
		{"3/14", "", false},
		{"Smarch 2020", "", false},
		{"20", "", false},
		{"2020-3", "", false},
		{"2020-13", "", false},
		{"2020-03-14T00:00", "", false},
	}
	for _, tt := range tests {
		got, ok := parseSaidOn(tt.in)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("parseSaidOn(%q) = (%q, %v), want (%q, %v)", tt.in, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestSaidOnInputValue(t *testing.T) {
	tests := []struct{ stored, want string }{
		{"2020", "2020"},
		{"2020-03", "3/2020"},
		{"2020-03-14", "3/14/2020"},
		{"2026-12-03", "12/3/2026"},
		{"sometime in 2020", "sometime in 2020"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := saidOnInputValue(tt.stored); got != tt.want {
			t.Errorf("saidOnInputValue(%q) = %q, want %q", tt.stored, got, tt.want)
		}
	}
}

func TestSaidOnInputValueRoundTrips(t *testing.T) {
	// Saving the edit modal without touching the date must keep it as is.
	for _, stored := range []string{"2020", "2020-03", "2020-03-14", "2026-12-03"} {
		in := saidOnInputValue(stored)
		if got, ok := parseSaidOn(in); !ok || got != stored {
			t.Errorf("parseSaidOn(%q) = (%q, %v), want (%q, true)", in, got, ok, stored)
		}
	}
}

func TestAttribution(t *testing.T) {
	tests := []struct{ author, saidOn, want string }{
		{"Ethan", "2020", "-- Ethan, 2020"},
		{"Ethan", "2020-03", "-- Ethan, March 2020"},
		{"Ethan", "2020-03-14", "-- Ethan, March 14, 2020"},
		{"Ethan", "", "-- Ethan"},
		{"", "2020", "-- 2020"},
		{"", "", ""},
	}
	for _, tt := range tests {
		if got := attribution(tt.author, tt.saidOn); got != tt.want {
			t.Errorf("attribution(%q, %q) = %q, want %q", tt.author, tt.saidOn, got, tt.want)
		}
	}
}

func TestQuoteText(t *testing.T) {
	if got := quoteText(postgres.Quote{Quote: "hi"}); got != "hi" {
		t.Errorf("no metadata: got %q, want %q", got, "hi")
	}
	if got := quoteText(postgres.Quote{Quote: "hi", Author: "Ethan"}); got != "hi\n-- Ethan" {
		t.Errorf("with author: got %q", got)
	}
}

func TestNewQuoteMessageFitsDiscordLimit(t *testing.T) {
	q := postgres.Quote{
		ID:     uuid.New(),
		Quote:  strings.Repeat("a", MaxQuoteLength),
		Author: strings.Repeat("b", maxAuthorLength),
		SaidOn: "2020-09-30",
	}
	got := newQuoteMessage(q)
	if n := utf8.RuneCountInString(got); n > maxMessageLength {
		t.Errorf("message length %d exceeds %d", n, maxMessageLength)
	}
	if !strings.HasPrefix(got, "> __**Quote ID:**__ "+q.ID.String()) {
		t.Errorf("missing quote ID header: %q", got[:80])
	}
}

func TestNewQuoteMessageKeepsAttribution(t *testing.T) {
	author := strings.Repeat("b", maxAuthorLength)
	q := postgres.Quote{ID: uuid.New(), Quote: strings.Repeat("a", MaxQuoteLength), Author: author, SaidOn: "2020-09-30"}
	want := "\n-- " + author + ", September 30, 2020"
	for name, got := range map[string]string{
		"newQuoteMessage":      newQuoteMessage(q),
		"quoteMessage":         quoteMessage("", q),
		"deleteConfirmMessage": deleteConfirmMessage(q).Content,
	} {
		if n := utf8.RuneCountInString(got); n > maxMessageLength {
			t.Errorf("%s: length %d exceeds %d", name, n, maxMessageLength)
		}
		if !strings.HasSuffix(got, want) {
			t.Errorf("%s: attribution cut off; ends with %q", name, got[len(got)-60:])
		}
	}
}
