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
	// maxSaidOnLength fits the longest accepted date, "September 30, 2020".
	maxSaidOnLength = 20
	// maxTextInputLength is Discord's limit for a text input.
	maxTextInputLength = 4000
)

// quoteModal builds the add/edit modal with the quote, author and said-on
// inputs, pre-filled from q.
func quoteModal(customID, title string, q postgres.Quote) discord.ModalCreate {
	saidOn := saidOnInputValue(q.SaidOn)
	return discord.NewModalCreateBuilder().
		SetCustomID(customID).
		SetTitle(title).
		AddActionRow(withValue(
			discord.NewTextInput(quoteInputID, discord.TextInputStyleParagraph, "Quote").
				WithRequired(true).
				WithMaxLength(inputMaxLength(MaxQuoteLength, q.Quote)).
				WithPlaceholder("Type your quote here..."),
			q.Quote)).
		AddActionRow(withValue(
			discord.NewTextInput(authorInputID, discord.TextInputStyleShort, "Who said it").
				WithRequired(false).
				WithMaxLength(inputMaxLength(maxAuthorLength, q.Author)),
			q.Author)).
		AddActionRow(withValue(
			discord.NewTextInput(saidOnInputID, discord.TextInputStyleShort, "When was it said").
				WithRequired(false).
				WithMaxLength(inputMaxLength(maxSaidOnLength, saidOn)).
				WithPlaceholder("2020, 3/2020 or 3/14/2020"),
			saidOn)).
		Build()
}

// inputMaxLength is limit, raised to fit value when it is already longer.
// Older or imported quotes can hold longer values, and Discord rejects a
// modal whose pre-filled value exceeds the input's max length. Capped at
// Discord's limit for a text input.
func inputMaxLength(limit int, value string) int {
	return min(max(limit, utf8.RuneCountInString(value)), maxTextInputLength)
}

func withValue(input discord.TextInputComponent, value string) discord.TextInputComponent {
	if value == "" {
		return input
	}
	return input.WithValue(value)
}
