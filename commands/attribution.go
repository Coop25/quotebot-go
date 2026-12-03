package commands

import (
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Coop25/quotebot-go/accessors/postgres"
)

// saidOnFormatHelp is shown when "When was it said" is not a valid date.
const saidOnFormatHelp = `"When was it said" has to be a year like 2020, a month like 3/2020, or a date like 3/14/2020.`

// saidOnPrecision is how exactly a said-on value is known, with its layouts
// for storing, displaying and pre-filling the edit modal. Stored values are
// year-first (2020-03-14) so they sort; people type and see American dates.
type saidOnPrecision struct{ stored, display, input string }

var (
	saidOnYear  = saidOnPrecision{"2006", "2006", "2006"}
	saidOnMonth = saidOnPrecision{"2006-01", "January 2006", "1/2006"}
	saidOnDay   = saidOnPrecision{"2006-01-02", "January 2, 2006", "1/2/2006"}
)

// saidOnStored maps the length of a stored said-on value to its precision.
var saidOnStored = map[int]saidOnPrecision{4: saidOnYear, 7: saidOnMonth, 10: saidOnDay}

// saidOnInputs are the accepted ways to type "When was it said": month first,
// American style. Leading zeros are optional; month names ignore case.
// Year-first dates are accepted too, since they can't be misread.
var saidOnInputs = []struct {
	layout    string
	precision saidOnPrecision
}{
	{"2006", saidOnYear},
	{"1/2006", saidOnMonth},
	{"1-2006", saidOnMonth},
	{"January 2006", saidOnMonth},
	{"Jan 2006", saidOnMonth},
	{"2006-01", saidOnMonth},
	{"1/2/2006", saidOnDay},
	{"1-2-2006", saidOnDay},
	{"January 2, 2006", saidOnDay},
	{"January 2 2006", saidOnDay},
	{"Jan 2, 2006", saidOnDay},
	{"Jan 2 2006", saidOnDay},
	{"2006-01-02", saidOnDay},
}

// parseSaidOn validates a typed "When was it said" value and returns it in
// stored form, e.g. "3/14/2020" becomes "2020-03-14". Empty input is allowed
// and returns "". Go rejects impossible dates like 2/30/2020.
func parseSaidOn(s string) (string, bool) {
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return "", true
	}
	for _, in := range saidOnInputs {
		if t, err := time.Parse(in.layout, s); err == nil {
			return t.Format(in.precision.stored), true
		}
	}
	return "", false
}

// reformatSaidOn renders a stored said-on value with the layout pick chooses
// from its precision. Values that don't parse are returned as stored.
func reformatSaidOn(saidOn string, pick func(saidOnPrecision) string) string {
	p, ok := saidOnStored[len(saidOn)]
	if !ok {
		return saidOn
	}
	t, err := time.Parse(p.stored, saidOn)
	if err != nil {
		return saidOn
	}
	return t.Format(pick(p))
}

// formatSaidOn renders a stored said-on value for display, e.g. "March 2020".
func formatSaidOn(saidOn string) string {
	return reformatSaidOn(saidOn, func(p saidOnPrecision) string { return p.display })
}

// saidOnInputValue is a stored said-on value as the edit modal shows it,
// e.g. "3/14/2020", so saving without changes keeps the same date.
func saidOnInputValue(saidOn string) string {
	return reformatSaidOn(saidOn, func(p saidOnPrecision) string { return p.input })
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
