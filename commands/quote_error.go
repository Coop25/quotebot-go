package commands

import (
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/disgoorg/disgo/discord"
)

// quoteAttachmentName is the file a quote is attached as when it is too long
// to repeat in an error reply.
const quoteAttachmentName = "quote.txt"

// quoteInput is what was typed into the add or edit quote modal.
type quoteInput struct {
	Quote, Author, SaidOn string
}

func modalQuoteInput(data discord.ModalSubmitInteractionData) quoteInput {
	return quoteInput{
		Quote:  data.Text(quoteInputID),
		Author: data.Text(authorInputID),
		SaidOn: data.Text(saidOnInputID),
	}
}

// replyQuoteError is replyError for a quote modal submission: it also repeats
// what the user typed, which Discord otherwise throws away.
func replyQuoteError(event messageCreator, reason string, in quoteInput) {
	if err := event.CreateMessage(quoteErrorMessage(reason, in)); err != nil {
		slog.Error("error on sending error response", slog.Any("err", err))
	}
}

// quoteErrorMessage is an ephemeral reply giving the reason a quote wasn't
// saved, followed by what was typed so it can be copied into a new attempt.
// Empty fields are left out. A quote too long to fit in the message is
// attached as quote.txt instead.
func quoteErrorMessage(reason string, in quoteInput) discord.MessageCreate {
	b := discord.NewMessageCreateBuilder().
		SetEphemeral(true).
		SetAllowedMentions(noMentions)

	var details string
	if author := strings.TrimSpace(in.Author); author != "" {
		details += "\n**Who said it:** " + author
	}
	if saidOn := strings.TrimSpace(in.SaidOn); saidOn != "" {
		details += "\n**When was it said:** " + saidOn
	}
	hasQuote := strings.TrimSpace(in.Quote) != ""
	if !hasQuote && details == "" {
		return b.SetContent(reason).Build()
	}

	intro := reason + "\n\nHere's what you entered, so you can copy it and try again:"
	content := intro + details
	if hasQuote {
		content = intro + "\n**Quote:**\n```\n" + keepFenceClosed(in.Quote) + "\n```" + details
		if utf8.RuneCountInString(content) > maxMessageLength {
			content = intro + "\n**Quote:** attached as " + quoteAttachmentName + " (too long to show here)" + details
			b.AddFile(quoteAttachmentName, "", strings.NewReader(in.Quote))
		}
	}
	// Only huge pre-filled fields from an imported quote can still overflow.
	return b.SetContent(truncate(content, maxMessageLength)).Build()
}

// keepFenceClosed stops a "```" in s from ending the code block it is shown
// in, by putting a zero-width space after each backtick. Text without "```"
// is returned unchanged so it copies back exactly.
func keepFenceClosed(s string) string {
	if !strings.Contains(s, "```") {
		return s
	}
	return strings.ReplaceAll(s, "`", "`​")
}
