# Quote metadata and /edit-quote — design

## Why

Quotes are stored as bare text. We want to know who added a quote, when, who
said it and when it was said. New quotes record this going forward; old quotes
(~1,200) stay blank unless someone fills them in by hand with a new
`/edit-quote` command, limited to a role.

## Goals

- New quotes record `added_by` and `created_at` automatically.
- `/add-quote` gets optional "Who said it" and "When was it said" fields.
- `/edit-quote id:<uuid>` opens a pre-filled modal to change the text and the
  metadata of an existing quote.
- `/delete-quote id:<uuid>` removes a quote after a confirmation button.
- `/edit-quote` and `/delete-quote` are admin-only by default; the server can
  allow more roles in Discord's settings.
- Export/import carry the new fields.

## Non-goals

- No backfill of old quotes from Discord history or search (investigated:
  search works, but judged not worth the effort). Message Content intent can be
  turned back off.
- No change to how quotes are displayed (`/quote`, `/multi-quote`, webhook).
  Many old quotes already end in `-- Name, Year`, so showing author separately
  would duplicate it. Revisit later.
- No parsing of `-- Name, Year` into `author`.
- "Added by" is not editable (needs a disgo upgrade for a user picker in a
  modal; v0.18.12 lacks the Label component). It is set only for new quotes.

## Anti-goals

- Never overwrite or invent metadata for old quotes (no `now()` default on
  existing rows).
- Don't break existing export files.

## Approaches considered (permission to edit/delete)

- **A. Bot-side role check** (`EDITOR_ROLE_ID` env var). Enforced by the bot,
  lives in config; needs a redeploy to change.
- **B. Discord command permissions** (chosen). Register `/edit-quote` and
  `/delete-quote` with `DefaultMemberPermissions = 0` (hidden from everyone but
  admins); the server admin can allow a role in Server Settings → Integrations
  → Quote Bot. Discord
  enforces it server-side. Caveats accepted: admins can always use it; anyone
  with Manage Server can change it; if the command is ever deleted and
  re-created it gets a new ID and the role must be set again.
- A + B: rejected as unnecessary for a self-run server.

## Bill of materials

### 1. Migration tracking — `accessors/postgres/migrations.go`
- Add a `schema_migrations (filename TEXT PRIMARY KEY, applied_at TIMESTAMPTZ)`
  table; run each `.sql` file once, in name order, each in a transaction;
  record it after success.
- Existing databases: `001` is `IF NOT EXISTS`, so running it once more on the
  first upgraded start is harmless and then it is recorded.

### 2. New migration — `migrations/002_add_quote_metadata.sql`
```sql
ALTER TABLE quotes ADD COLUMN IF NOT EXISTS added_by   VARCHAR(255);
ALTER TABLE quotes ADD COLUMN IF NOT EXISTS created_at TIMESTAMPTZ;
ALTER TABLE quotes ADD COLUMN IF NOT EXISTS author     TEXT;
ALTER TABLE quotes ADD COLUMN IF NOT EXISTS said_on    TEXT;
```
All nullable, no defaults. `said_on` is free text so a year ("2020") or a full
date both work.

### 3. Model and accessor — `accessors/postgres/models.go`, `add_quote.go`, new `edit_quote.go`
- `Quote` gains `AddedBy`, `CreatedAt`, `Author`, `SaidOn` (nullable types).
- `AddQuote` takes the new values and sets `created_at` to now.
- New `GetQuote(guildID, id)`, `UpdateQuote(guildID, id, text, author, saidOn)`
  and `DeleteQuote(guildID, id)` on `PostgresAccessor`; all scoped to the
  guild. Unknown ID → `ErrQuoteNotFound`.
- Random-quote queries keep selecting only what they display.

### 4. `/add-quote` — `commands/add_quote.go`
- Modal gains two optional short text inputs: "Who said it", "When was it said".
- Submit handler passes them plus the submitting user's ID to `AddQuote`.
- Reply/webhook output unchanged.

### 5. `/edit-quote` — new `commands/edit_quote.go`
- Slash command `edit-quote` with required string option `id`,
  `DefaultMemberPermissions` = 0.
- Handler: parse UUID (bad → ephemeral error), load quote (missing → ephemeral
  error), open modal pre-filled with quote text, author, said-on.
- Modal custom ID `edit-quote-modal:<uuid>`; submit updates the quote and
  replies ephemerally with the new text.
- Exempt from cooldown and from `ALLOWED_CHANNELS` (like `/export`).

### 5b. `/delete-quote` — new `commands/delete_quote.go`
- Slash command `delete-quote` with required string option `id`,
  `DefaultMemberPermissions` = 0.
- Handler: parse UUID and load the quote (errors ephemeral), then reply
  ephemerally with the quote text and two buttons: **Delete** (danger) and
  **Cancel**. Button custom IDs `delete-quote-confirm:<uuid>` /
  `delete-quote-cancel:<uuid>`.
- Confirm deletes and edits the message to "Deleted."; cancel edits it to
  "Cancelled." Already-deleted quote → "That quote no longer exists."
- Exempt from cooldown and from `ALLOWED_CHANNELS`.
- Deletion is permanent; `/export` is the backup.

### 6. Wiring — `main.go`
- Register `/edit-quote` and `/delete-quote` and their handlers in
  `buildCommands`.
- `modalListener` currently matches custom IDs exactly; change it to match on
  the part before `:` so the edit modal can carry the quote ID.
- Add a listener for button presses (`ComponentInteractionCreate`), routed the
  same way by the custom ID prefix. The bot handles no buttons today.

### 7. Export/import — `accessors/postgres/transfer.go`, `commands/transfer*.go`
- Export includes the four new fields (omitted when empty).
- Import accepts files with or without them. Existing IDs are still skipped.

### 8. Tests
- Migration runner: runs once, records, skips on second run.
- Accessor: add with metadata, get, update, delete, not-found, guild scoping.
- Custom ID parsing for modals and buttons; edit/delete handler validation.
- Transfer: old-format file still imports; new fields round-trip.

### 9. Docs — `README.md`
- Describe `/edit-quote` and `/delete-quote`, that they are admin-only by
  default, and how to allow a role in Server Settings → Integrations.

## Left to the builder

- Exact Go types for nullable fields, input max lengths, ephemeral message wording.
