package commands

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Coop25/quotebot-go/accessors/postgres"
)

// saidOnFormatHelp is shown when "When was it said" is not a valid date.
const saidOnFormatHelp = "Use a year like 2020, a month like 2020-03, or a date like 2020-03-14."

// saidOnLayouts maps each accepted input length to its parse layout and the
// layout used to display it.
var saidOnLayouts = map[int]struct{ parse, display string }{
	4:  {"2006", "2006"},
	7:  {"2006-01", "January 2006"},
	10: {"2006-01-02", "January 2, 2006"},
}

// parseSaidOn validates a "When was it said" value. Empty input is allowed
// and returns "". Otherwise it must be a real YYYY, YYYY-MM or YYYY-MM-DD.
func parseSaidOn(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", true
	}
	layout, ok := saidOnLayouts[len(s)]
	if !ok {
		return "", false
	}
	t, err := time.Parse(layout.parse, s)
	// Re-formatting rejects input Go accepts loosely, like unpadded parts.
	if err != nil || t.Format(layout.parse) != s {
		return "", false
	}
	return s, true
}

// formatSaidOn renders a stored said-on value for display, e.g. "March 2020".
// Values that don't parse are shown as stored.
func formatSaidOn(saidOn string) string {
	layout, ok := saidOnLayouts[len(saidOn)]
	if !ok {
		return saidOn
	}
	t, err := time.Parse(layout.parse, saidOn)
	if err != nil {
		return saidOn
	}
	return t.Format(layout.display)
}

// attribution returns the "-- who, when" line for a quote, or "" when
// neither is known.
func attribution(author, saidOn string) string {
	var parts []string
	if author != "" {
		parts = append(parts, author)
	}
	if saidOn != "" {
		parts = append(parts, formatSaidOn(saidOn))
	}
	if len(parts) == 0 {
		return ""
	}
	return "-- " + strings.Join(parts, ", ")
}

// quoteText is a quote as shown to users: its text, plus the attribution line
// when there is one.
func quoteText(q postgres.Quote) string {
	if line := attribution(q.Author, q.SaidOn); line != "" {
		return q.Quote + "\n" + line
	}
	return q.Quote
}

// newQuoteMessage is the message posted when a quote is added or edited: the
// quote ID header, the quote and its attribution line.
func newQuoteMessage(q postgres.Quote) string {
	return quoteMessage("> __**Quote ID:**__ "+q.ID.String()+"\n\n", q)
}

// quoteMessage is header followed by the quote and its attribution line, fit
// to Discord's message limit. When it is too long the quote text is shortened,
// so the attribution line always shows in full.
func quoteMessage(header string, q postgres.Quote) string {
	line := attribution(q.Author, q.SaidOn)
	if line == "" {
		return truncate(header+q.Quote, maxMessageLength)
	}
	line = "\n" + line
	room := maxMessageLength - utf8.RuneCountInString(header) - utf8.RuneCountInString(line)
	if room < 1 {
		return truncate(header+q.Quote+line, maxMessageLength)
	}
	return header + truncate(q.Quote, room) + line
}
