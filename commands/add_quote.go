package commands

import (
	"log/slog"
	"strings"

	"github.com/Coop25/quotebot-go/accessors/postgres"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/webhook"
)

var AddQuoteCommandCreate = discord.SlashCommandCreate{
	Name:        "add-quote",
	Description: "Opens the add a quote box",
	Options:     []discord.ApplicationCommandOption{},
}
var AddQuoteModalName = AddQuoteCommandCreate.Name + "-modal"

func SendAddQuote(event *events.ApplicationCommandInteractionCreate, pg postgres.PostgresAccessor) error {
	err := event.Modal(quoteModal(AddQuoteModalName, "Add a Quote", postgres.Quote{}))
	if err != nil {
		slog.Error("error on creating modal", slog.Any("err", err))
	}
	return err
}

// HandleAddQuoteModalSubmit saves a submitted quote. newQuoteWebhook may be nil
// when no webhook is configured.
func HandleAddQuoteModalSubmit(event *events.ModalSubmitInteractionCreate, pg postgres.PostgresAccessor, newQuoteWebhook webhook.Client) {
	quote := event.Data.Text(quoteInputID)

	if quote == "" {
		slog.Error("error on retrieving quote component")
		replyError(event, "Your quote was empty, so nothing was saved.")
		return
	}
	saidOn, ok := parseSaidOn(event.Data.Text(saidOnInputID))
	if !ok {
		replyError(event, saidOnFormatHelp+" Your quote was not saved.")
		return
	}
	guildID := event.GuildID().String()

	message, err := pg.AddQuote(quote, guildID, postgres.QuoteMeta{
		AddedBy: event.User().ID.String(),
		Author:  strings.TrimSpace(event.Data.Text(authorInputID)),
		SaidOn:  saidOn,
	})
	if err != nil {
		slog.Error("error on adding quote", slog.Any("err", err))
		replyError(event, "Something went wrong while saving your quote. Please try again later.")
		return
	}
	slog.Info("Added quote", slog.Any("quote", message.Quote))

	content := "> __**Quote ID:**__ " + message.ID.String() + "\n\n" + quoteText(message)

	if newQuoteWebhook != nil {
		_, err = newQuoteWebhook.CreateMessage(discord.WebhookMessageCreate{
			Content:         content,
			AllowedMentions: noMentions,
		})
		if err != nil {
			slog.Error("error on sending webhook", slog.Any("err", err))
		}
		_, err = newQuoteWebhook.CreateMessage(discord.WebhookMessageCreate{
			Content: "**. . . . . . . . . . . . . . . . . . . . . . . . . . . .**",
		})
		if err != nil {
			slog.Error("error on sending webhook", slog.Any("err", err))
		}
	}

	err = event.CreateMessage(discord.NewMessageCreateBuilder().
		SetContent(truncate(content, maxMessageLength)).
		SetAllowedMentions(noMentions).
		Build(),
	)
	if err != nil {
		slog.Error("error on sending response", slog.Any("err", err))
	}
}
