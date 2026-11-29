package postgres

import (
	"time"

	"github.com/google/uuid"
)

func (a *postgresAccessor) AddQuote(quote string, guildID string, meta QuoteMeta) (Quote, error) {
	quoteUUID := uuid.New()
	// Postgres stores microseconds; truncate so the returned value matches.
	createdAt := time.Now().UTC().Truncate(time.Microsecond)
	_, err := a.db.Exec(
		`INSERT INTO quotes (id, quote, guild_id, added_by, created_at, author, said_on)
		 VALUES ($1, $2, $3, NULLIF($4, ''), $5, NULLIF($6, ''), NULLIF($7, ''))`,
		quoteUUID, quote, guildID, meta.AddedBy, createdAt, meta.Author, meta.SaidOn)
	if err != nil {
		return Quote{}, err
	}

	return Quote{
		ID:        quoteUUID,
		Quote:     quote,
		GuildID:   guildID,
		AddedBy:   meta.AddedBy,
		CreatedAt: &createdAt,
		Author:    meta.Author,
		SaidOn:    meta.SaidOn,
	}, nil
}
