package commands

import (
	"strings"
	"testing"

	"github.com/Coop25/quotebot-go/accessors/postgres"
	"github.com/disgoorg/disgo/discord"
)

// modalInputs returns the text inputs of a modal, one per action row.
func modalInputs(t *testing.T, m discord.ModalCreate) []discord.TextInputComponent {
	t.Helper()
	var inputs []discord.TextInputComponent
	for _, c := range m.Components {
		row, ok := c.(discord.ActionRowComponent)
		if !ok || len(row) != 1 {
			t.Fatalf("expected action rows with one input each, got %#v", c)
		}
		input, ok := row[0].(discord.TextInputComponent)
		if !ok {
			t.Fatalf("expected a text input, got %#v", row[0])
		}
		inputs = append(inputs, input)
	}
	return inputs
}

func TestQuoteModalInputs(t *testing.T) {
	m := quoteModal("x", "T", postgres.Quote{Quote: "hi", Author: "Ethan", SaidOn: "2020-03-14"})
	if m.CustomID != "x" || m.Title != "T" {
		t.Errorf("custom ID/title: got %q/%q", m.CustomID, m.Title)
	}
	inputs := modalInputs(t, m)
	if len(inputs) != 3 {
		t.Fatalf("got %d inputs, want 3", len(inputs))
	}

	quote, author, saidOn := inputs[0], inputs[1], inputs[2]
	if quote.CustomID != quoteInputID || quote.Style != discord.TextInputStyleParagraph || !quote.Required || quote.Value != "hi" || quote.MaxLength != MaxQuoteLength {
		t.Errorf("quote input: %+v", quote)
	}
	if author.CustomID != authorInputID || author.Style != discord.TextInputStyleShort || author.Required || author.Value != "Ethan" || author.MaxLength != 100 || author.Label != "Who said it" {
		t.Errorf("author input: %+v", author)
	}
	if saidOn.CustomID != saidOnInputID || saidOn.Style != discord.TextInputStyleShort || saidOn.Required || saidOn.Value != "3/14/2020" || saidOn.MaxLength != maxSaidOnLength ||
		saidOn.Label != "When was it said" || saidOn.Placeholder != "2020, 3/2020 or 3/14/2020" {
		t.Errorf("said-on input: %+v", saidOn)
	}
}

func TestQuoteModalLongQuote(t *testing.T) {
	long := strings.Repeat("a", 2500)
	inputs := modalInputs(t, quoteModal("x", "T", postgres.Quote{Quote: long}))
	if inputs[0].MaxLength != 2500 || inputs[0].Value != long {
		t.Errorf("long quote input: max %d, value length %d", inputs[0].MaxLength, len(inputs[0].Value))
	}
}

func TestQuoteModalLongMetadata(t *testing.T) {
	// Imported quotes can hold values longer than the inputs normally allow;
	// Discord rejects a modal whose pre-filled value exceeds max length.
	author := strings.Repeat("b", 150)
	saidOn := "sometime in the summer of 2020"
	inputs := modalInputs(t, quoteModal("x", "T", postgres.Quote{Quote: "q", Author: author, SaidOn: saidOn}))
	if inputs[1].MaxLength != 150 || inputs[1].Value != author {
		t.Errorf("author input: max %d, value %q", inputs[1].MaxLength, inputs[1].Value)
	}
	if inputs[2].MaxLength != len(saidOn) || inputs[2].Value != saidOn {
		t.Errorf("said-on input: max %d, value %q", inputs[2].MaxLength, inputs[2].Value)
	}
}
