package postgres

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

// ErrQuoteNotFound is returned when no quote with the given ID exists in the guild.
var ErrQuoteNotFound = errors.New("quote not found")

// quoteColumns is the column list scanned by scanQuote.
const quoteColumns = "id, guild_id, quote, added_by, created_at, author, said_on"

// rowScanner is implemented by *sql.Row and *sql.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

// scanQuote reads one row selected with quoteColumns.
func scanQuote(row rowScanner) (Quote, error) {
	var (
		q                       Quote
		addedBy, author, saidOn sql.NullString
		createdAt               sql.NullTime
	)
	if err := row.Scan(&q.ID, &q.GuildID, &q.Quote, &addedBy, &createdAt, &author, &saidOn); err != nil {
		return Quote{}, err
	}
	q.AddedBy, q.Author, q.SaidOn = addedBy.String, author.String, saidOn.String
	if createdAt.Valid {
		t := createdAt.Time.UTC()
		q.CreatedAt = &t
	}
	return q, nil
}

func (a *postgresAccessor) GetQuote(guildID string, id uuid.UUID) (Quote, error) {
	row := a.db.QueryRow("SELECT "+quoteColumns+" FROM quotes WHERE guild_id = $1 AND id = $2", guildID, id)
	q, err := scanQuote(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Quote{}, ErrQuoteNotFound
	}
	if err != nil {
		return Quote{}, fmt.Errorf("getting quote: %w", err)
	}
	return q, nil
}

// UpdateQuote changes a quote's text, author and said-on. Empty author or
// saidOn clears them. Who added it and when are left unchanged.
func (a *postgresAccessor) UpdateQuote(guildID string, id uuid.UUID, text, author, saidOn string) (Quote, error) {
	row := a.db.QueryRow(
		`UPDATE quotes SET quote = $3, author = NULLIF($4, ''), said_on = NULLIF($5, '')
		 WHERE guild_id = $1 AND id = $2
		 RETURNING `+quoteColumns,
		guildID, id, text, author, saidOn)
	q, err := scanQuote(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Quote{}, ErrQuoteNotFound
	}
	if err != nil {
		return Quote{}, fmt.Errorf("updating quote: %w", err)
	}
	return q, nil
}

func (a *postgresAccessor) DeleteQuote(guildID string, id uuid.UUID) error {
	res, err := a.db.Exec("DELETE FROM quotes WHERE guild_id = $1 AND id = $2", guildID, id)
	if err != nil {
		return fmt.Errorf("deleting quote: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("deleting quote: %w", err)
	}
	if n == 0 {
		return ErrQuoteNotFound
	}
	return nil
}
