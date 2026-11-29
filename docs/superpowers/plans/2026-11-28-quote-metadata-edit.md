# Quote Metadata, /edit-quote and /delete-quote Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Record who added a quote, when, who said it and when it was said; show "-- who, when" under quotes; add admin-only `/edit-quote` and `/delete-quote`.

**Architecture:** Migrations become tracked (run once each). A new migration adds four nullable columns. The Postgres accessor gains get/update/delete by guild + ID. Commands follow the existing pattern (`commands/*.go` handlers wired in `main.go`); modal and button custom IDs carry the quote ID as `<prefix>:<uuid>` and are routed by prefix.

**Tech Stack:** Go, disgo v0.18.12, lib/pq, Postgres 16, google/uuid.

**Spec:** `docs/superpowers/specs/2026-11-28-quote-metadata-edit-design.md`

## Global Constraints

- Do not upgrade disgo. v0.18.12 only (no Label component, no user picker in modals).
- New columns are nullable with no defaults; never write `now()` or any value into existing rows.
- Empty optional text (author, said-on, added-by) is stored as SQL `NULL`, never `''`.
- `/edit-quote` and `/delete-quote`: `DefaultMemberPermissions: json.NewNullablePtr(discord.PermissionAdministrator)` (same as `/export`), exempt from cooldown and from `ALLOWED_CHANNELS`, all replies ephemeral.
- Every query on a single quote is scoped by `guild_id`.
- User-facing quote text is sent with `SetAllowedMentions(noMentions)`.
- Database tests need `TEST_DATABASE_URL` (skipped otherwise); CI sets it. Before claiming a DB task done, run them against a real Postgres (e.g. `docker run --rm -d -p 5432:5432 -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=quotebot postgres:16` then `TEST_DATABASE_URL=postgres://postgres:postgres@localhost:5432/quotebot?sslmode=disable`).
- `gofmt -l .` empty, `go vet ./...` clean, `go test -race ./...` passing after every task.

## Review Focus

1. Old quotes longer than 1900 characters (saved before `MaxQuoteLength`): pre-filling the edit modal with a value over the input's max length makes Discord reject the modal. Expected: the input's max length is `max(MaxQuoteLength, len)` capped at Discord's 4000; quotes over 4000 get an ephemeral "too long to edit here". Test in Task 4.
2. A quote ID with surrounding spaces, wrong format, or the nil UUID passed to `/edit-quote` or `/delete-quote`. Expected: an ephemeral "That isn't a valid quote ID." and no DB call. Test in Task 4 (`parseQuoteID`).
3. A valid quote ID from another guild. Expected: "not found", never edited or deleted. Test in Task 2.
4. Clearing author/said-on in the edit modal. Expected: stored `NULL`, and the next edit modal shows them empty. Test in Task 2.
5. An invalid "When was it said" (e.g. `March 2020`, `2021-02-29`) on add or edit. Expected: ephemeral format help, nothing saved, and on add no webhook post. Tests in Task 2b (`parseSaidOn`); handled in Tasks 3 and 4.
6. Pressing Delete twice, or after someone else deleted it. Expected: "That quote no longer exists.", no error. Test in Task 2 (`DeleteQuote` returns `ErrQuoteNotFound`) and handled in Task 5.

---

### Task 1: Tracked migrations + metadata columns

**Files:**
- Modify: `accessors/postgres/migrations.go`
- Create: `migrations/002_add_quote_metadata.sql`
- Create: `accessors/postgres/migrations_test.go`

**Interfaces:**
- Produces: `runMigrations(db *sql.DB, migrationsDir string) error` (same signature), table `schema_migrations(filename TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`, columns `quotes.added_by VARCHAR(255)`, `quotes.created_at TIMESTAMPTZ`, `quotes.author TEXT`, `quotes.said_on TEXT`.

- [ ] **Step 1: Write failing tests** in `migrations_test.go` using `newTestAccessor`'s DB setup pattern (open `TEST_DATABASE_URL`, skip if unset):
  - `TestMigrationRunsOnce`: temp dir with `<unique>_create.sql` containing `CREATE TABLE mig_test_<unique> (id int);` (no `IF NOT EXISTS`, unique = `strings.ReplaceAll(uuid.NewString(), "-", "")`). Call `runMigrations` twice → both `nil`. `SELECT count(*) FROM schema_migrations WHERE filename = $1` → 1. Cleanup drops the table and deletes the row.
  - `TestMigrationFailureNotRecorded`: temp dir with `<unique>_bad.sql` containing `THIS IS NOT SQL;` → `runMigrations` returns an error; filename not in `schema_migrations`.
  - `TestMetadataColumnsExist`: after `newTestAccessor(t)`, `SELECT added_by, created_at, author, said_on FROM quotes LIMIT 0` succeeds.
- [ ] **Step 2: Run** `go test ./accessors/postgres/ -run 'Migration|Metadata' -v` with `TEST_DATABASE_URL` set. Expected: FAIL (second run errors with "already exists"; columns missing).
- [ ] **Step 3: Implement.** `runMigrations` creates `schema_migrations` if missing, reads applied filenames, then for each `.sql` file in name order not yet applied: begin tx, exec file, insert filename, commit (rollback on error, return `fmt.Errorf("failed to execute migration %s: %w", …)`). Log only migrations actually run. Write `002_add_quote_metadata.sql` exactly as in the spec (four `ALTER TABLE quotes ADD COLUMN IF NOT EXISTS …`).
- [ ] **Step 4: Run** `go test ./accessors/postgres/ -v` with `TEST_DATABASE_URL`. Expected: all PASS (existing tests too; `newTestAccessor` still runs migrations twice).
- [ ] **Step 5: Commit** `feat: track applied migrations; add quote metadata columns`.

### Task 2: Accessor — metadata on add, get/update/delete

**Files:**
- Modify: `accessors/postgres/models.go`, `accessors/postgres/add_quote.go`, `accessors/postgres/postgres_test.go`
- Create: `accessors/postgres/edit_quote.go`, `accessors/postgres/edit_quote_test.go`

**Interfaces:**
- Consumes: Task 1 columns.
- Produces:
  ```go
  type Quote struct {
      ID        uuid.UUID
      Quote     string
      GuildID   string
      AddedBy   string     // Discord user ID; "" = unknown
      CreatedAt *time.Time // nil = unknown
      Author    string     // who said it; "" = unknown
      SaidOn    string     // free text, e.g. "2020"; "" = unknown
  }
  type QuoteMeta struct{ AddedBy, Author, SaidOn string }
  var ErrQuoteNotFound = errors.New("quote not found")

  // PostgresAccessor additions / changes:
  AddQuote(quote string, guildID string, meta QuoteMeta) (Quote, error) // sets CreatedAt = now (UTC)
  GetQuote(guildID string, id uuid.UUID) (Quote, error)
  UpdateQuote(guildID string, id uuid.UUID, text, author, saidOn string) (Quote, error) // returns updated quote
  DeleteQuote(guildID string, id uuid.UUID) error
  ```

- [ ] **Step 1: Write failing tests** in `edit_quote_test.go`:
  - `TestAddQuoteStoresMeta`: `AddQuote("q", g, QuoteMeta{AddedBy: "123", Author: "Ethan", SaidOn: "2020"})`, then `GetQuote` → same AddedBy/Author/SaidOn, `CreatedAt` non-nil and within 1 minute of now.
  - `TestAddQuoteEmptyMetaIsNull`: add with zero `QuoteMeta`; `SELECT added_by IS NULL AND author IS NULL AND said_on IS NULL FROM quotes WHERE id=$1` → true.
  - `TestUpdateQuote`: update text/author/saidOn → returned and re-fetched values match; `AddedBy` and `CreatedAt` unchanged. Then update with `author=""`, `saidOn=""` → columns are `NULL` (raw SQL check) and `GetQuote` returns `""`.
  - `TestQuoteGuildScoping`: quote in guild A; `GetQuote`, `UpdateQuote`, `DeleteQuote` with guild B → `ErrQuoteNotFound` (`errors.Is`), and the quote is unchanged in A.
  - `TestDeleteQuote`: delete → `nil`; `GetQuote` → `ErrQuoteNotFound`; delete again → `ErrQuoteNotFound`.
  - `TestGetQuoteUnknownID`: `GetQuote(g, uuid.New())` → `ErrQuoteNotFound`.
  - `TestRandomQuotesIncludeAttribution`: one quote with Author "Ethan", SaidOn "2020" in a fresh guild → `GetRandomQuote` and `GetRandomQuotes(g, 5)` return Author and SaidOn.
- [ ] **Step 2: Run** `go test ./accessors/postgres/ -v` with `TEST_DATABASE_URL`. Expected: compile FAIL (undefined `QuoteMeta`, `GetQuote`…).
- [ ] **Step 3: Implement.** Write NULLs with `NULLIF($n, '')`; scan nullable columns via `sql.NullString` / `sql.NullTime`. Update/Delete use `RowsAffected() == 0` → `ErrQuoteNotFound`. Update existing `AddQuote(text, guildID)` calls in `postgres_test.go` and `transfer_test.go` to pass `QuoteMeta{}`. Random-quote queries also select `author` and `said_on`. Change the one caller in `commands/add_quote.go` to `pg.AddQuote(quote, guildID, postgres.QuoteMeta{AddedBy: event.User().ID.String()})` (Task 3 adds the other fields).
- [ ] **Step 4: Run** `go build ./... && go vet ./... && go test ./accessors/postgres/ -v` with `TEST_DATABASE_URL`. Expected: PASS.
- [ ] **Step 5: Commit** `feat: store quote metadata; add get, update and delete`.

### Task 2b: Date validation + attribution line in `/quote` and `/multi-quote`

**Files:**
- Create: `commands/attribution.go`, `commands/attribution_test.go`
- Modify: `commands/quote.go`, `commands/multi_quote.go`, `commands/multi_quote_test.go`

**Interfaces:**
- Consumes: `Quote.Author`, `Quote.SaidOn` (Task 2).
- Produces (used by Tasks 3 and 4):
  ```go
  const saidOnFormatHelp = "Use a year like 2020, a month like 2020-03, or a date like 2020-03-14."
  // parseSaidOn trims s; "" → ("", true); valid YYYY / YYYY-MM / YYYY-MM-DD (real calendar date) → (normalized, true); else ("", false).
  func parseSaidOn(s string) (string, bool)
  // attribution returns "-- Ethan, March 14, 2020" etc.; "" when both are empty.
  func attribution(author, saidOn string) string
  // quoteText returns q.Quote, plus "\n" + attribution when it is non-empty.
  func quoteText(q postgres.Quote) string
  ```

- [ ] **Step 1: Write failing tests** in `attribution_test.go` (table-driven):
  - `parseSaidOn`: `"2020"`→`"2020"`; `" 2020-03 "`→`"2020-03"`; `"2020-03-14"`→`"2020-03-14"`; `""`→`("",true)`; `"2020-3"`, `"2020-13"`, `"2021-02-29"`, `"March 2020"`, `"20"`, `"2020-03-14T00:00"` → not ok. `"2020-3-4"` → not ok (zero-padded only).
  - `attribution`: `("Ethan","2020")`→`"-- Ethan, 2020"`; `("Ethan","2020-03")`→`"-- Ethan, March 2020"`; `("Ethan","2020-03-14")`→`"-- Ethan, March 14, 2020"`; `("Ethan","")`→`"-- Ethan"`; `("","2020")`→`"-- 2020"`; `("","")`→`""`.
  - `quoteText`: no metadata → exactly `q.Quote`; with author → `q.Quote + "\n-- Ethan"`.
  - `multi_quote_test.go`: a quote with Author renders its attribution line directly under its text.
- [ ] **Step 2: Run** `go test ./commands/ -run 'SaidOn|Attribution|QuoteText|MultiQuote' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.** Parse with `time.Parse` using layouts `2006`, `2006-01`, `2006-01-02` chosen by length (4, 7, 10), then require `t.Format(layout) == s` to reject non-padded input. Format with `2006`, `January 2006`, `January 2, 2006`. Use `quoteText(q)` in place of `q.Quote` in `SendRandomQuote` and in `renderMultiQuote`.
- [ ] **Step 4: Run** `go test -race ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat: show who said a quote and when`.

### Task 3: `/add-quote` optional fields

**Files:**
- Modify: `commands/add_quote.go`
- Create: `commands/quote_modal.go`, `commands/quote_modal_test.go`

**Interfaces:**
- Consumes: `AddQuote(quote, guildID, QuoteMeta)`.
- Produces (used by Task 4):
  ```go
  const (
      quoteInputID  = "quote"
      authorInputID = "author"
      saidOnInputID = "said-on"
      maxAuthorLength = 100
      maxSaidOnLength = 10
      maxTextInputLength = 4000 // Discord's limit
  )
  // quoteModal builds a modal with the quote, author and said-on inputs, pre-filled from the given values.
  func quoteModal(customID, title string, q postgres.Quote) discord.ModalCreate
  ```

- [ ] **Step 1: Write failing tests** in `quote_modal_test.go`:
  - `TestQuoteModalInputs`: `quoteModal("x", "T", postgres.Quote{Quote: "hi", Author: "Ethan", SaidOn: "2020"})` → 3 action rows; inputs in order `quote` (paragraph, required, value "hi", max 1900), `author` (short, not required, value "Ethan", max 100, label "Who said it"), `said-on` (short, not required, value "2020", max 10, label "When was it said"; placeholder `2020, 2020-03 or 2020-03-14`).
  - `TestQuoteModalLongQuote`: quote of 2500 runes → `quote` input max length 2500 and value intact.
- [ ] **Step 2: Run** `go test ./commands/ -run QuoteModal -v`. Expected: FAIL (undefined `quoteModal`).
- [ ] **Step 3: Implement** `quoteModal`. Quote input max length is `max(MaxQuoteLength, runeCount(q.Quote))` capped at `maxTextInputLength`; `WithValue` only when non-empty. Change `SendAddQuote` to `quoteModal(AddQuoteModalName, "Add a Quote", postgres.Quote{})`. In `HandleAddQuoteModalSubmit`, read author (trimmed) and said-on; `parseSaidOn` fails → `replyError(event, saidOnFormatHelp)` and save nothing; else pass `QuoteMeta{AddedBy: event.User().ID.String(), Author: …, SaidOn: normalized}`. Reply and webhook post use `quoteText(message)` in place of `message.Quote`.
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat: optional who/when fields on /add-quote`.

### Task 4: `/edit-quote` + prefix routing for modals

**Files:**
- Create: `commands/edit_quote.go`, `commands/edit_quote_test.go`, `commands/custom_id.go`, `commands/custom_id_test.go`
- Modify: `main.go`, `main_test.go`

**Interfaces:**
- Consumes: `GetQuote`, `UpdateQuote`, `ErrQuoteNotFound`, `quoteModal`, input ID constants.
- Produces:
  ```go
  // custom_id.go
  func joinCustomID(prefix, arg string) string            // "prefix:arg"
  func SplitCustomID(customID string) (prefix, arg string) // arg "" when no ':'
  func parseQuoteID(s string) (uuid.UUID, bool)           // trims space; false for invalid or uuid.Nil

  // edit_quote.go
  var EditQuoteCommandCreate discord.SlashCommandCreate // name "edit-quote", required string option "id"
  const EditQuoteModalName = "edit-quote-modal"
  func SendEditQuote(event *events.ApplicationCommandInteractionCreate, pg postgres.PostgresAccessor) error
  func HandleEditQuoteModalSubmit(event *events.ModalSubmitInteractionCreate, pg postgres.PostgresAccessor, _ webhook.Client)
  ```

- [ ] **Step 1: Write failing tests.**
  - `custom_id_test.go`: `SplitCustomID("edit-quote-modal:abc")` → `("edit-quote-modal","abc")`; `SplitCustomID("add-quote-modal")` → `("add-quote-modal","")`; `joinCustomID` round-trips. `parseQuoteID`: `" <valid uuid> "` → ok; `"nope"`, `""`, `"00000000-0000-0000-0000-000000000000"` → not ok.
  - `edit_quote_test.go`: `EditQuoteCommandCreate` has name `edit-quote`, a required string option `id`, and `DefaultMemberPermissions` = Administrator.
  - `main_test.go`: `TestBuildCommandsEditDelete` — `edit-quote` is registered with a handler regardless of `EnableTransferCommands` and is in `nonCooldownCommands` and `anyChannelCommands`. (Extend for `delete-quote` in Task 5.)
- [ ] **Step 2: Run** `go test ./... -run 'CustomID|ParseQuoteID|EditQuote|EditDelete' -v`. Expected: FAIL (undefined).
- [ ] **Step 3: Implement.**
  - `SendEditQuote`: invalid ID → `replyError(event, "That isn't a valid quote ID.")`; `ErrQuoteNotFound` → `"No quote with that ID exists in this server."`; other error → generic error. Quote over 4000 runes → `"That quote is too long to edit here."`. Otherwise respond with `quoteModal(joinCustomID(EditQuoteModalName, id.String()), "Edit Quote", q)` via `CreateInteractionResponse` like `SendAddQuote`. Return errors as other handlers do (so the cooldown logic stays consistent; it's exempt anyway).
  - `HandleEditQuoteModalSubmit`: parse ID from custom ID; empty quote → "Your quote was empty, so nothing was changed."; `parseSaidOn` fails → `replyError(event, saidOnFormatHelp)`, nothing saved; call `UpdateQuote` with trimmed author and normalized said-on; not found → "That quote no longer exists."; success → ephemeral `"> __**Quote ID:**__ <id>\n\n" + quoteText(updated)` with `noMentions`.
  - `main.go`: register in `buildCommands`; add to `nonCooldownCommands` and `anyChannelCommands`; `modalListener` looks up `modalHandlers[prefix]` using `commands.SplitCustomID`; add `commands.EditQuoteModalName: commands.HandleEditQuoteModalSubmit`.
- [ ] **Step 4: Run** `go test -race ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat: add admin-only /edit-quote`.

### Task 5: `/delete-quote` + button routing

**Files:**
- Create: `commands/delete_quote.go`, `commands/delete_quote_test.go`
- Modify: `main.go`, `main_test.go`

**Interfaces:**
- Consumes: `GetQuote`, `DeleteQuote`, `ErrQuoteNotFound`, `parseQuoteID`, `joinCustomID`, `SplitCustomID`.
- Produces:
  ```go
  var DeleteQuoteCommandCreate discord.SlashCommandCreate // name "delete-quote", required string option "id"
  const (
      DeleteQuoteConfirmID = "delete-quote-confirm"
      DeleteQuoteCancelID  = "delete-quote-cancel"
  )
  func deleteConfirmMessage(q postgres.Quote) discord.MessageCreate
  func SendDeleteQuote(event *events.ApplicationCommandInteractionCreate, pg postgres.PostgresAccessor) error
  func HandleDeleteQuoteButton(event *events.ComponentInteractionCreate, pg postgres.PostgresAccessor)
  ```

- [ ] **Step 1: Write failing tests** in `delete_quote_test.go`:
  - `DeleteQuoteCommandCreate`: name `delete-quote`, required string option `id`, Administrator default permission.
  - `TestDeleteConfirmMessage`: ephemeral; content starts with `"Delete this quote?"` and contains the quote text (truncated to fit 2000); one action row with a danger button `Delete` custom ID `delete-quote-confirm:<id>` and a secondary button `Cancel` custom ID `delete-quote-cancel:<id>`; allowed mentions = `noMentions`.
  - `main_test.go`: extend `TestBuildCommandsEditDelete` for `delete-quote`.
- [ ] **Step 2: Run** `go test ./... -run 'DeleteQuote|DeleteConfirm|EditDelete' -v`. Expected: FAIL.
- [ ] **Step 3: Implement.**
  - `SendDeleteQuote`: same ID/not-found/error replies as `SendEditQuote`; then `event.CreateMessage(deleteConfirmMessage(q))`.
  - `HandleDeleteQuoteButton`: split custom ID; cancel → `UpdateMessage` content `"Cancelled. The quote was not deleted."`, buttons cleared (`ClearContainerComponents`); confirm → `DeleteQuote(guildID, id)`: `nil` → `"Deleted quote <id>."`; `ErrQuoteNotFound` → `"That quote no longer exists."`; other error → `"Something went wrong while deleting the quote. Please try again later."` (keep buttons so they can retry). Log errors with `slog`.
  - `main.go`: register command; add to `nonCooldownCommands` and `anyChannelCommands`; add `componentHandlers = map[string]func(*events.ComponentInteractionCreate, postgres.PostgresAccessor)` keyed by prefix with both button IDs → `HandleDeleteQuoteButton`; add a `componentListener` (same guild check as the others) dispatched from the event listener for `*events.ComponentInteractionCreate`.
- [ ] **Step 4: Run** `go test -race ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit** `feat: add admin-only /delete-quote with confirmation`.

### Task 6: Export/import carry metadata

**Files:**
- Modify: `commands/transfer_file.go`, `commands/transfer_file_test.go`, `accessors/postgres/transfer.go`, `accessors/postgres/transfer_test.go`

**Interfaces:**
- Consumes: `Quote` metadata fields.
- Produces: export format version **2**; `exportQuote` gains `AddedBy string \`json:"added_by,omitempty"\``, `CreatedAt string \`json:"created_at,omitempty"\`` (RFC3339 UTC), `Author string \`json:"author,omitempty"\``, `SaidOn string \`json:"said_on,omitempty"\``. `decodeExport` accepts versions 1 and 2. `AllQuotes` and `ImportQuotes` read/write the four columns (empty → NULL).

- [ ] **Step 1: Write failing tests.**
  - `transfer_file_test.go`: `TestExportRoundTripMeta` — encode quotes with all metadata set, decode → equal (CreatedAt equal via `time.Equal`), file `version` is 2. `TestDecodeVersion1File` — a literal v1 JSON with only id/guild_id/quote decodes with empty metadata. `TestExportOmitsEmptyMeta` — a quote without metadata encodes with no `added_by`/`created_at`/`author`/`said_on` keys. `TestDecodeBadCreatedAt` — `"created_at": "yesterday"` → error mentioning the quote number.
  - `transfer_test.go`: `TestImportQuotesKeepsMeta` — import a quote with metadata, `GetQuote` returns it; `AllQuotes` includes it with the metadata.
- [ ] **Step 2: Run** `go test ./commands/ ./accessors/postgres/ -run 'Export|Decode|Import' -v` (with `TEST_DATABASE_URL`). Expected: FAIL.
- [ ] **Step 3: Implement** as in Interfaces. Update the `exportFormatVersion` comment: version 2 adds optional metadata; version 1 files still import.
- [ ] **Step 4: Run** `go test -race ./... && go vet ./...` (with `TEST_DATABASE_URL`). Expected: PASS.
- [ ] **Step 5: Commit** `feat: include quote metadata in export/import`.

### Task 7: README

**Files:**
- Modify: `README.md`

- [ ] **Step 1:** Under Features, add: optional "Who said it" / "When was it said" on `/add-quote`; `/edit-quote id:` and `/delete-quote id:`, admin-only by default, and how to allow a role (Server Settings → Integrations → Quote Bot → the command → add the role). Note deletion is permanent; `/export` first for a backup. Note quotes added before this version have no added-by/date info.
- [ ] **Step 2:** In the TODO list, add ticked items "Edit Quote Command" and "Delete Quote Command"; leave the other items as they are.
- [ ] **Step 3: Run** `gofmt -l . && go vet ./... && go test -race ./...`. Expected: no gofmt output; PASS.
- [ ] **Step 4: Commit** `docs: document quote editing and deletion`.
