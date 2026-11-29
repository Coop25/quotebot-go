package commands

import (
	"testing"

	"github.com/disgoorg/disgo/discord"
)

// assertAdminQuoteIDCommand checks a command is admin-only by default and
// takes a required string option "id".
func assertAdminQuoteIDCommand(t *testing.T, c discord.SlashCommandCreate, name string) {
	t.Helper()
	if c.Name != name {
		t.Errorf("name: got %q, want %q", c.Name, name)
	}
	if c.DefaultMemberPermissions == nil || c.DefaultMemberPermissions.IsNull() || c.DefaultMemberPermissions.Value() != discord.PermissionAdministrator {
		t.Errorf("%s should default to Administrator only, got %+v", name, c.DefaultMemberPermissions)
	}
	if len(c.Options) != 1 {
		t.Fatalf("%s: got %d options, want 1", name, len(c.Options))
	}
	opt, ok := c.Options[0].(discord.ApplicationCommandOptionString)
	if !ok || opt.Name != "id" || !opt.Required {
		t.Errorf("%s: want a required string option \"id\", got %#v", name, c.Options[0])
	}
}

func TestEditQuoteCommand(t *testing.T) {
	assertAdminQuoteIDCommand(t, EditQuoteCommandCreate, "edit-quote")
}
