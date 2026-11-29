package commands

import (
	"testing"

	"github.com/Coop25/quotebot-go/accessors/postgres"
)

func TestParseSaidOn(t *testing.T) {
	tests := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"2020", "2020", true},
		{" 2020-03 ", "2020-03", true},
		{"2020-03-14", "2020-03-14", true},
		{"", "", true},
		{"   ", "", true},
		{"2020-3", "", false},
		{"2020-13", "", false},
		{"2021-02-29", "", false},
		{"March 2020", "", false},
		{"20", "", false},
		{"2020-03-14T00:00", "", false},
		{"2020-3-4", "", false},
	}
	for _, tt := range tests {
		got, ok := parseSaidOn(tt.in)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("parseSaidOn(%q) = (%q, %v), want (%q, %v)", tt.in, got, ok, tt.want, tt.wantOK)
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
