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
- "Added by" and "created at" are stored but never displayed.
- No date picker (Discord modals have none); the date is a validated text box.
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
All nullable, no defaults. `said_on` is text holding a validated, normalized
date of one of three precisions: `2020`, `2020-03` or `2020-03-14`.

### 2b. When-it-was-said input and attribution line
- The "When was it said" input accepts `YYYY`, `YYYY-MM` or `YYYY-MM-DD`
  (surrounding spaces ignored; must be a real calendar date; empty allowed).
  Anything else rejects the whole submit with an ephemeral "Use a year like
  2020, a month like 2020-03, or a date like 2020-03-14." and saves nothing.
- Quotes are shown with an attribution line under the text, only when author
  or said-on is set:
  - both: `-- Ethan, 2020` / `-- Ethan, March 2020` / `-- Ethan, March 14, 2020`
  - author only: `-- Ethan`
  - said-on only: `-- 2020` (etc.)
  - neither: nothing added (all old quotes look as they do today)
- Shown in `/quote`, `/multi-quote`, the `/add-quote` reply and the new-quote
  webhook post. Old quotes that already end in `-- Name, Year` will show it
  twice if the fields are also filled; the fix is to remove it from the text in
  the same edit.

### 3. Model and accessor — `accessors/postgres/models.go`, `add_quote.go`, new `edit_quote.go`
- `Quote` gains `AddedBy`, `CreatedAt`, `Author`, `SaidOn` (nullable types).
- `AddQuote` takes the new values and sets `created_at` to now.
- New `GetQuote(guildID, id)`, `UpdateQuote(guildID, id, text, author, saidOn)`
  and `DeleteQuote(guildID, id)` on `PostgresAccessor`; all scoped to the
  guild. Unknown ID → `ErrQuoteNotFound`.
- Random-quote queries also select `author` and `said_on` for the attribution line.

### 4. `/add-quote` — `commands/add_quote.go`
- Modal gains two optional short text inputs: "Who said it", "When was it said".
- Submit handler validates the date (2b), then passes the fields plus the
  submitting user's ID to `AddQuote`.
- Reply and webhook post include the attribution line (2b).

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
