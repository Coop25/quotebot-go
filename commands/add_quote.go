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
	in := modalQuoteInput(event.Data)

	if in.Quote == "" {
		slog.Error("error on retrieving quote component")
		replyQuoteError(event, "Your quote was empty, so nothing was saved.", in)
		return
	}
	saidOn, ok := parseSaidOn(in.SaidOn)
	if !ok {
		replyQuoteError(event, saidOnFormatHelp+" Your quote was not saved.", in)
		return
	}
	guildID := event.GuildID().String()

	message, err := pg.AddQuote(in.Quote, guildID, postgres.QuoteMeta{
		AddedBy: event.User().ID.String(),
		Author:  strings.TrimSpace(in.Author),
		SaidOn:  saidOn,
	})
	if err != nil {
		slog.Error("error on adding quote", slog.Any("err", err))
		replyQuoteError(event, "Something went wrong while saving your quote. Please try again later.", in)
		return
	}
	slog.Info("Added quote", slog.Any("quote", message.Quote))

	content := newQuoteMessage(message)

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
		SetContent(content).
		SetAllowedMentions(noMentions).
		Build(),
	)
	if err != nil {
		slog.Error("error on sending response", slog.Any("err", err))
	}
}
