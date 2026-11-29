package commands

import (
	"errors"
	"log/slog"

	"github.com/Coop25/quotebot-go/accessors/postgres"
	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/json"
	"github.com/google/uuid"
)

// DeleteQuoteCommandCreate is hidden from everyone but admins by default; the
// server can allow more roles in Server Settings → Integrations.
var DeleteQuoteCommandCreate = discord.SlashCommandCreate{
	Name:                     "delete-quote",
	Description:              "Permanently delete a quote",
	DefaultMemberPermissions: json.NewNullablePtr(discord.PermissionAdministrator),
	Options: []discord.ApplicationCommandOption{
		discord.ApplicationCommandOptionString{
			Name:        "id",
			Description: "The quote's ID (use /quote show-id:true to see it)",
			Required:    true,
		},
	},
}

const (
	DeleteQuoteConfirmID = "delete-quote-confirm"
	DeleteQuoteCancelID  = "delete-quote-cancel"
)

const deleteConfirmPrefix = "Delete this quote? This can't be undone.\n\n"

// deleteConfirmMessage asks the user to confirm deleting q.
func deleteConfirmMessage(q postgres.Quote) discord.MessageCreate {
	id := q.ID.String()
	return discord.NewMessageCreateBuilder().
		SetContent(truncate(deleteConfirmPrefix+quoteText(q), maxMessageLength)).
		SetEphemeral(true).
		SetAllowedMentions(noMentions).
		AddActionRow(
			discord.NewDangerButton("Delete", joinCustomID(DeleteQuoteConfirmID, id)),
			discord.NewSecondaryButton("Cancel", joinCustomID(DeleteQuoteCancelID, id)),
		).
		Build()
}

func SendDeleteQuote(event *events.ApplicationCommandInteractionCreate, pg postgres.PostgresAccessor) error {
	q, ok, err := lookupQuoteForCommand(event, pg)
	if !ok {
		return err
	}
	err = event.CreateMessage(deleteConfirmMessage(q))
	if err != nil {
		slog.Error("error on sending delete confirmation", slog.Any("err", err))
	}
	return err
}

// HandleDeleteQuoteButton handles the Delete and Cancel buttons on the
// confirmation message.
func HandleDeleteQuoteButton(event *events.ComponentInteractionCreate, pg postgres.PostgresAccessor) {
	action, arg := SplitCustomID(event.Data.CustomID())

	finish := func(content string) {
		err := event.UpdateMessage(discord.NewMessageUpdateBuilder().
			SetContent(content).
			ClearContainerComponents().
			SetAllowedMentions(noMentions).
			Build(),
		)
		if err != nil {
			slog.Error("error on updating delete confirmation", slog.Any("err", err))
		}
	}

	if action == DeleteQuoteCancelID {
		finish("Cancelled. The quote was not deleted.")
		return
	}

	id, err := uuid.Parse(arg)
	if err != nil {
		slog.Error("delete button with invalid quote id", slog.String("custom_id", event.Data.CustomID()))
		finish("Something went wrong while deleting the quote. Please try again later.")
		return
	}

	err = pg.DeleteQuote(event.GuildID().String(), id)
	switch {
	case err == nil:
		slog.Info("Deleted quote", slog.String("id", id.String()), slog.String("by", event.User().ID.String()))
		finish("Deleted quote " + id.String() + ".")
	case errors.Is(err, postgres.ErrQuoteNotFound):
		finish("That quote no longer exists.")
	default:
		// Keep the buttons so they can retry.
		slog.Error("error on deleting quote", slog.Any("err", err))
		replyError(event, "Something went wrong while deleting the quote. Please try again later.")
	}
}
