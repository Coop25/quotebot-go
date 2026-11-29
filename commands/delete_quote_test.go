package commands

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Coop25/quotebot-go/accessors/postgres"
	"github.com/disgoorg/disgo/discord"
	"github.com/google/uuid"
)

func TestDeleteQuoteCommand(t *testing.T) {
	assertAdminQuoteIDCommand(t, DeleteQuoteCommandCreate, "delete-quote")
}

func TestDeleteConfirmMessage(t *testing.T) {
	q := postgres.Quote{ID: uuid.New(), Quote: "bye <@123>"}
	m := deleteConfirmMessage(q)

	if m.Flags&discord.MessageFlagEphemeral == 0 {
		t.Error("confirmation should be ephemeral")
	}
	if !strings.HasPrefix(m.Content, "Delete this quote?") || !strings.Contains(m.Content, q.Quote) {
		t.Errorf("content: %q", m.Content)
	}
	if m.AllowedMentions != noMentions {
		t.Error("confirmation should not ping anyone")
	}
	if len(m.Components) != 1 {
		t.Fatalf("got %d component rows, want 1", len(m.Components))
	}
	row, ok := m.Components[0].(discord.ActionRowComponent)
	if !ok || len(row) != 2 {
		t.Fatalf("want one action row with two buttons, got %#v", m.Components[0])
	}
	del, _ := row[0].(discord.ButtonComponent)
	cancel, _ := row[1].(discord.ButtonComponent)
	if del.Style != discord.ButtonStyleDanger || del.Label != "Delete" || del.CustomID != "delete-quote-confirm:"+q.ID.String() {
		t.Errorf("delete button: %+v", del)
	}
	if cancel.Style != discord.ButtonStyleSecondary || cancel.Label != "Cancel" || cancel.CustomID != "delete-quote-cancel:"+q.ID.String() {
		t.Errorf("cancel button: %+v", cancel)
	}
}

func TestDeleteConfirmMessageLongQuote(t *testing.T) {
	q := postgres.Quote{ID: uuid.New(), Quote: strings.Repeat("x", 3000)}
	if n := utf8.RuneCountInString(deleteConfirmMessage(q).Content); n > maxMessageLength {
		t.Errorf("content length %d exceeds %d", n, maxMessageLength)
	}
}
