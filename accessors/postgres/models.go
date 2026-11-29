package postgres

import (
	"time"

	"github.com/google/uuid"
)

type PostgresAccessor interface {
	GetRandomQuote(guildID string) (Quote, error)
	GetRandomQuotes(guildID string, limit int) ([]Quote, error)
	AddQuote(quote string, guildID string, meta QuoteMeta) (Quote, error)
	GetQuote(guildID string, id uuid.UUID) (Quote, error)
	UpdateQuote(guildID string, id uuid.UUID, text, author, saidOn string) (Quote, error)
	DeleteQuote(guildID string, id uuid.UUID) error
	AllQuotes() ([]Quote, error)
	ImportQuotes(quotes []Quote) (imported int, err error)
}

type Quote struct {
	ID      uuid.UUID
	Quote   string
	GuildID string
	// AddedBy is the Discord user ID of whoever added the quote; "" if unknown.
	AddedBy string
	// CreatedAt is when the quote was added; nil if unknown.
	CreatedAt *time.Time
	// Author is who said the quote; "" if unknown.
	Author string
	// SaidOn is when it was said: "2020", "2020-03" or "2020-03-14"; "" if unknown.
	SaidOn string
}

// QuoteMeta holds the optional details saved with a new quote.
type QuoteMeta struct {
	AddedBy string
	Author  string
	SaidOn  string
}
