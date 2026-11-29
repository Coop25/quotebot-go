package commands

import (
	"errors"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/Coop25/quotebot-go/accessors/postgres"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/webhook"
	"github.com/disgoorg/json"
	"github.com/google/uuid"
)

// EditQuoteCommandCreate is hidden from everyone but admins by default; the
// server can allow more roles in Server Settings → Integrations.
var EditQuoteCommandCreate = discord.SlashCommandCreate{
	Name:                     "edit-quote",
	Description:              "Change a quote's text, who said it, or when",
	DefaultMemberPermissions: json.NewNullablePtr(discord.PermissionAdministrator),
	Options: []discord.ApplicationCommandOption{
		discord.ApplicationCommandOptionString{
			Name:        "id",
			Description: "The quote's ID (use /quote show-id:true to see it)",
			Required:    true,
		},
	},
}

const EditQuoteModalName = "edit-quote-modal"

// lookupQuoteForCommand reads the "id" option and loads the quote, replying
// with an ephemeral error when that fails. ok is false when it replied.
func lookupQuoteForCommand(event *events.ApplicationCommandInteractionCreate, pg postgres.PostgresAccessor) (postgres.Quote, bool, error) {
	data := event.SlashCommandInteractionData()
	id, valid := parseQuoteID(data.String("id"))
	if !valid {
		replyError(event, "That isn't a valid quote ID.")
		return postgres.Quote{}, false, nil
	}
	q, err := pg.GetQuote(event.GuildID().String(), id)
	if errors.Is(err, postgres.ErrQuoteNotFound) {
		replyError(event, "No quote with that ID exists in this server.")
		return postgres.Quote{}, false, nil
	}
	if err != nil {
		slog.Error("error on getting quote", slog.Any("err", err))
		replyError(event, "Something went wrong while getting the quote. Please try again later.")
		return postgres.Quote{}, false, err
	}
	return q, true, nil
}

func SendEditQuote(event *events.ApplicationCommandInteractionCreate, pg postgres.PostgresAccessor) error {
	q, ok, err := lookupQuoteForCommand(event, pg)
	if !ok {
		return err
	}
	if utf8.RuneCountInString(q.Quote) > maxTextInputLength {
		replyError(event, "That quote is too long to edit here.")
		return nil
	}
	err = event.Modal(quoteModal(joinCustomID(EditQuoteModalName, q.ID.String()), "Edit Quote", q))
	if err != nil {
		slog.Error("error on creating edit modal", slog.Any("err", err))
	}
	return err
}

// HandleEditQuoteModalSubmit saves an edited quote. The webhook is unused; the
// parameter matches the other modal handlers.
func HandleEditQuoteModalSubmit(event *events.ModalSubmitInteractionCreate, pg postgres.PostgresAccessor, _ webhook.Client) {
	_, arg := SplitCustomID(event.Data.CustomID)
	id, err := uuid.Parse(arg)
	if err != nil {
		slog.Error("edit modal with invalid quote id", slog.String("custom_id", event.Data.CustomID))
		replyError(event, "Something went wrong while saving the quote. Please try again later.")
		return
	}

	text := event.Data.Text(quoteInputID)
	if text == "" {
		replyError(event, "Your quote was empty, so nothing was changed.")
		return
	}
	saidOn, ok := parseSaidOn(event.Data.Text(saidOnInputID))
	if !ok {
		replyError(event, saidOnFormatHelp+" Nothing was changed.")
		return
	}

	updated, err := pg.UpdateQuote(event.GuildID().String(), id, text, strings.TrimSpace(event.Data.Text(authorInputID)), saidOn)
	if errors.Is(err, postgres.ErrQuoteNotFound) {
		replyError(event, "That quote no longer exists.")
		return
	}
	if err != nil {
		slog.Error("error on updating quote", slog.Any("err", err))
		replyError(event, "Something went wrong while saving the quote. Please try again later.")
		return
	}

	err = event.CreateMessage(discord.NewMessageCreateBuilder().
		SetContent(truncate("> __**Quote ID:**__ "+updated.ID.String()+"\n\n"+quoteText(updated), maxMessageLength)).
		SetEphemeral(true).
		SetAllowedMentions(noMentions).
		Build(),
	)
	if err != nil {
		slog.Error("error on sending response", slog.Any("err", err))
	}
}
