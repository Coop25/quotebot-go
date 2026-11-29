package postgres

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAddQuoteStoresMeta(t *testing.T) {
	a := newTestAccessor(t)
	g := newGuildID()

	added, err := a.AddQuote("q", g, QuoteMeta{AddedBy: "123", Author: "Ethan", SaidOn: "2020"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.GetQuote(g, added.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Quote != "q" || got.GuildID != g || got.AddedBy != "123" || got.Author != "Ethan" || got.SaidOn != "2020" {
		t.Errorf("GetQuote: got %+v", got)
	}
	if got.CreatedAt == nil || time.Since(*got.CreatedAt) > time.Minute || time.Since(*got.CreatedAt) < -time.Minute {
		t.Errorf("CreatedAt: got %v, want about now", got.CreatedAt)
	}
}

func TestAddQuoteEmptyMetaIsNull(t *testing.T) {
	a := newTestAccessor(t)
	q, err := a.AddQuote("q", newGuildID(), QuoteMeta{})
	if err != nil {
		t.Fatal(err)
	}
	var allNull bool
	err = a.db.QueryRow("SELECT added_by IS NULL AND author IS NULL AND said_on IS NULL FROM quotes WHERE id = $1", q.ID).Scan(&allNull)
	if err != nil {
		t.Fatal(err)
	}
	if !allNull {
		t.Error("empty metadata should be stored as NULL")
	}
}

func TestUpdateQuote(t *testing.T) {
	a := newTestAccessor(t)
	g := newGuildID()
	added, err := a.AddQuote("old", g, QuoteMeta{AddedBy: "123"})
	if err != nil {
		t.Fatal(err)
	}

	updated, err := a.UpdateQuote(g, added.ID, "new", "Ethan", "2020-03")
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.GetQuote(g, added.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []Quote{updated, got} {
		if q.Quote != "new" || q.Author != "Ethan" || q.SaidOn != "2020-03" {
			t.Errorf("after update: got %+v", q)
		}
		if q.AddedBy != "123" || q.CreatedAt == nil || !q.CreatedAt.Equal(*added.CreatedAt) {
			t.Errorf("update changed added_by/created_at: got %+v, added %+v", q, added)
		}
	}

	// Clearing the optional fields stores NULL.
	if _, err := a.UpdateQuote(g, added.ID, "new", "", ""); err != nil {
		t.Fatal(err)
	}
	var cleared bool
	if err := a.db.QueryRow("SELECT author IS NULL AND said_on IS NULL FROM quotes WHERE id = $1", added.ID).Scan(&cleared); err != nil {
		t.Fatal(err)
	}
	if !cleared {
		t.Error("cleared author/said_on should be NULL")
	}
	got, err = a.GetQuote(g, added.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Author != "" || got.SaidOn != "" {
		t.Errorf("cleared fields: got %+v", got)
	}
}

func TestQuoteGuildScoping(t *testing.T) {
	a := newTestAccessor(t)
	guildA, guildB := newGuildID(), newGuildID()
	q, err := a.AddQuote("in A", guildA, QuoteMeta{})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := a.GetQuote(guildB, q.ID); !errors.Is(err, ErrQuoteNotFound) {
		t.Errorf("GetQuote other guild: got %v, want ErrQuoteNotFound", err)
	}
	if _, err := a.UpdateQuote(guildB, q.ID, "hacked", "", ""); !errors.Is(err, ErrQuoteNotFound) {
		t.Errorf("UpdateQuote other guild: got %v, want ErrQuoteNotFound", err)
	}
	if err := a.DeleteQuote(guildB, q.ID); !errors.Is(err, ErrQuoteNotFound) {
		t.Errorf("DeleteQuote other guild: got %v, want ErrQuoteNotFound", err)
	}

	got, err := a.GetQuote(guildA, q.ID)
	if err != nil {
		t.Fatalf("quote gone from its own guild: %v", err)
	}
	if got.Quote != "in A" {
		t.Errorf("quote changed by another guild: %+v", got)
	}
}

func TestDeleteQuote(t *testing.T) {
	a := newTestAccessor(t)
	g := newGuildID()
	q, err := a.AddQuote("bye", g, QuoteMeta{})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.DeleteQuote(g, q.ID); err != nil {
		t.Fatalf("DeleteQuote: %v", err)
	}
	if _, err := a.GetQuote(g, q.ID); !errors.Is(err, ErrQuoteNotFound) {
		t.Errorf("GetQuote after delete: got %v, want ErrQuoteNotFound", err)
	}
	if err := a.DeleteQuote(g, q.ID); !errors.Is(err, ErrQuoteNotFound) {
		t.Errorf("second DeleteQuote: got %v, want ErrQuoteNotFound", err)
	}
}

func TestGetQuoteUnknownID(t *testing.T) {
	a := newTestAccessor(t)
	if _, err := a.GetQuote(newGuildID(), uuid.New()); !errors.Is(err, ErrQuoteNotFound) {
		t.Errorf("got %v, want ErrQuoteNotFound", err)
	}
}

func TestRandomQuotesIncludeAttribution(t *testing.T) {
	a := newTestAccessor(t)
	g := newGuildID()
	if _, err := a.AddQuote("q", g, QuoteMeta{Author: "Ethan", SaidOn: "2020"}); err != nil {
		t.Fatal(err)
	}

	q, err := a.GetRandomQuote(g)
	if err != nil {
		t.Fatal(err)
	}
	if q.Author != "Ethan" || q.SaidOn != "2020" {
		t.Errorf("GetRandomQuote: got %+v", q)
	}
	quotes, err := a.GetRandomQuotes(g, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 1 || quotes[0].Author != "Ethan" || quotes[0].SaidOn != "2020" {
		t.Errorf("GetRandomQuotes: got %+v", quotes)
	}
}
