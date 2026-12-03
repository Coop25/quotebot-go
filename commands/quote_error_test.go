package commands

import (
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/disgoorg/disgo/discord"
)

func assertEphemeral(t *testing.T, m discord.MessageCreate) {
	t.Helper()
	if !m.Flags.Has(discord.MessageFlagEphemeral) {
		t.Error("error reply should be ephemeral")
	}
	if m.AllowedMentions != noMentions {
		t.Error("error reply should not ping anyone it repeats")
	}
}

func TestQuoteErrorMessageEchoesInput(t *testing.T) {
	in := quoteInput{Quote: "hello\nworld", Author: "Ethan", SaidOn: "12/3/26"}
	m := quoteErrorMessage("Bad date.", in)
	assertEphemeral(t, m)
	if !strings.HasPrefix(m.Content, "Bad date.\n") {
		t.Errorf("reason should come first: %q", m.Content)
	}
	for _, want := range []string{"```\nhello\nworld\n```", "**Who said it:** Ethan", "**When was it said:** 12/3/26"} {
		if !strings.Contains(m.Content, want) {
			t.Errorf("missing %q in %q", want, m.Content)
		}
	}
	if len(m.Files) != 0 {
		t.Errorf("short input should not attach a file, got %d", len(m.Files))
	}
}

func TestQuoteErrorMessageNoInput(t *testing.T) {
	m := quoteErrorMessage("Nothing to save.", quoteInput{Author: "  "})
	assertEphemeral(t, m)
	if m.Content != "Nothing to save." {
		t.Errorf("got %q, want only the reason", m.Content)
	}
}

func TestQuoteErrorMessageSkipsEmptyFields(t *testing.T) {
	m := quoteErrorMessage("Oops.", quoteInput{Quote: "hi"})
	if strings.Contains(m.Content, "Who said it") || strings.Contains(m.Content, "When was it said") {
		t.Errorf("empty fields should be left out: %q", m.Content)
	}
}

func TestQuoteErrorMessageKeepsCodeBlockClosed(t *testing.T) {
	m := quoteErrorMessage("Oops.", quoteInput{Quote: "a ``` b ``````"})
	if n := strings.Count(m.Content, "```"); n != 2 {
		t.Errorf("want only the 2 fences, found %d in %q", n, m.Content)
	}
}

func TestQuoteErrorMessageAttachesLongQuote(t *testing.T) {
	quote := strings.Repeat("a", MaxQuoteLength)
	in := quoteInput{Quote: quote, Author: strings.Repeat("b", maxAuthorLength), SaidOn: "12/3/26"}
	m := quoteErrorMessage(saidOnFormatHelp+" Your quote was not saved.", in)
	assertEphemeral(t, m)
	if n := utf8.RuneCountInString(m.Content); n > maxMessageLength {
		t.Errorf("content length %d exceeds %d", n, maxMessageLength)
	}
	if strings.Contains(m.Content, quote) {
		t.Error("quote should move to the attachment, not the content")
	}
	if !strings.Contains(m.Content, in.Author) || !strings.Contains(m.Content, in.SaidOn) {
		t.Errorf("short fields should stay in the content: %q", m.Content)
	}
	if len(m.Files) != 1 || m.Files[0].Name != "quote.txt" {
		t.Fatalf("want one quote.txt attachment, got %#v", m.Files)
	}
	b, err := io.ReadAll(m.Files[0].Reader)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != quote {
		t.Error("attachment should hold the full quote")
	}
}

func TestQuoteErrorMessageFitsWithHugeFields(t *testing.T) {
	// Editing an imported quote can pre-fill fields far over the usual limits.
	in := quoteInput{
		Quote:  strings.Repeat("a", maxTextInputLength),
		Author: strings.Repeat("b", maxTextInputLength),
		SaidOn: strings.Repeat("c", maxTextInputLength),
	}
	m := quoteErrorMessage("Oops.", in)
	if n := utf8.RuneCountInString(m.Content); n > maxMessageLength {
		t.Errorf("content length %d exceeds %d", n, maxMessageLength)
	}
}
