package commands

import (
	"unicode/utf8"

	"github.com/Coop25/quotebot-go/accessors/postgres"
	"github.com/disgoorg/disgo/discord"
)

const (
	quoteInputID  = "quote"
	authorInputID = "author"
	saidOnInputID = "said-on"

	maxAuthorLength = 100
	maxSaidOnLength = 10
	// maxTextInputLength is Discord's limit for a text input.
	maxTextInputLength = 4000
)

// quoteModal builds the add/edit modal with the quote, author and said-on
// inputs, pre-filled from q.
func quoteModal(customID, title string, q postgres.Quote) discord.ModalCreate {
	// Quotes saved before MaxQuoteLength existed can be longer; Discord rejects
	// a modal whose pre-filled value exceeds the input's max length.
	quoteMax := min(max(MaxQuoteLength, utf8.RuneCountInString(q.Quote)), maxTextInputLength)

	return discord.NewModalCreateBuilder().
		SetCustomID(customID).
		SetTitle(title).
		AddActionRow(withValue(
			discord.NewTextInput(quoteInputID, discord.TextInputStyleParagraph, "Quote").
				WithRequired(true).
				WithMaxLength(quoteMax).
				WithPlaceholder("Type your quote here..."),
			q.Quote)).
		AddActionRow(withValue(
			discord.NewTextInput(authorInputID, discord.TextInputStyleShort, "Who said it").
				WithRequired(false).
				WithMaxLength(maxAuthorLength),
			q.Author)).
		AddActionRow(withValue(
			discord.NewTextInput(saidOnInputID, discord.TextInputStyleShort, "When was it said").
				WithRequired(false).
				WithMaxLength(maxSaidOnLength).
				WithPlaceholder("2020, 2020-03 or 2020-03-14"),
			q.SaidOn)).
		Build()
}

func withValue(input discord.TextInputComponent, value string) discord.TextInputComponent {
	if value == "" {
		return input
	}
	return input.WithValue(value)
}
