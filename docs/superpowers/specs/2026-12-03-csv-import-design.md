# CSV import of reading history

## Context
Moving a reading history into xiazki means re-adding every book by hand. The README lists "bulk import" as an open TODO. The user wants to upload one plain CSV with ISBN, start date and finish date. Missing metadata is filled the way the add-book autofill does it. Ratings and reviews are out of scope.

Decisions made with the user:
- **Plain CSV only.** No Goodreads-specific parser: Goodreads has no start dates and often has empty ISBNs. The user converts old exports into this format.
- **Entry point is a card on the Profile page,** not the navbar. Import is rare.
- **ISBNs that no source can find are reported and skipped.** No book is created from partial data.
- **Approach A:** upload, validate the whole file, then process rows a few at a time and stream a live result per row over SSE, the same way autofill does.

Alternatives rejected: one long blocking request (no feedback, proxy timeouts), and a browser-driven per-row JS loop (duplicates htmx/SSE).

## The CSV format
- A header row is required. Columns are matched by name, in any order, and unknown columns are ignored, which makes converting other exports easy.
- `isbn` (required): ISBN-10 or ISBN-13, normalized with `utils.StringToISBN`.
- `start_date`, `finish_date` (optional): `YYYY-MM-DD`.
- `status` (optional): `finished` | `reading` | `dropped` | `to_read`.
  - *My call:* when blank it is derived. A finish date means `finished`, a start date only means `reading`, and no dates means `to_read`. `dropped` must be given explicitly and uses `finish_date` as the drop date.
- Validation runs over the whole file before any write or network call. These are rejected with row numbers:
  - bad ISBN or date
  - finish before start
  - `reading` with a finish date
  - `finished`/`dropped` without a finish date
  - `to_read` with dates
  - the same ISBN twice in the file
- *My calls on limits:* 1 MB upload and at most 2000 rows.

## Per-row behaviour
1. **Book already in the DB by isbn10/isbn13:** no network lookup. Result: "already in library".
2. **Otherwise:** look the ISBN up in **all fetchers concurrently and merge** (`mergeBooks`, trust order), each with a 20s timeout.
   - Nothing found → "not found", skip.
   - Merged result has no title or author → "incomplete metadata", skip.
   - Otherwise download the cover (a failure is logged and the book is kept without a cover) and run `InsertBook`. If that returns `ErrConflict` (race, or the alternate ISBN already exists), look the book up again by ISBN and treat it as existing.
3. **Attach the user's data:**
   - Dates go through `InsertEvent` (start first, then end). Its existing semantics apply: an event replaces the old one of the same kind, and `ErrEventConflict` becomes a row error.
   - `to_read` goes through `SetToRead`.
   - Re-running the same file is therefore idempotent.
4. **Concurrency and cancellation:** 4 rows at a time. Closing the tab cancels the remaining rows. Rows already done stay imported, and DB writes for a row in progress use `context.WithoutCancel`.

## Implementation

**DB:** `internal/database/book.go`
- Add `GetBookIDByISBN(ctx, isbn10, isbn13 string) (int64, error)`. It returns `sql.ErrNoRows` when the book is absent.
- Test it in `db_test.go`.

**Shared ISBN lookup:** `internal/handler/autofill.go`, or a new `lookup.go`
- Extract `func (h *Handler) lookupISBN(ctx, isbn string) (*model.Book, error)`. It runs every fetcher's `GetISBN` concurrently, fills ISBN10/13 via `utils.ISBNPair` (as `lookupFunc` does), orders answers by source index and returns `mergeBooks(answers)`, or `httpjson.ErrNotFound`.
- Make it testable by building it over `[]Fetcher` (e.g. a free function `lookupISBN(ctx, fetchers, isbn)`), so it can be tested with a fake fetcher like the one in `cmd/seed/seed_test.go`.

**Import core:** new `internal/handler/import.go`, plus `import_test.go`
- `parseImportCSV(r io.Reader) ([]importRow, map[int]string /*row errors*/, error)` uses `encoding/csv` with `FieldsPerRecord = -1`, trims spaces and strips a UTF-8 BOM.
- `importRow{Line int; ISBN string; Start, Finish *time.Time; Status}`.
- `(h *Handler) importRow(ctx, userID, row) importResult`, where `importResult{Line, ISBN, Title, BookID, Outcome (added|existing|not_found|incomplete|error), Msg}`.
- Pending jobs are held in an in-memory `map[token]*importJob{userID, rows, created}` on the Handler, guarded by a mutex. A job is single-use (removed when the stream starts) and expires after 10 minutes, swept lazily on insert.

**Routes:** `cmd/xiazki/main.go`
- `POST /profile/import` with `auth, hx` and a 1 MB body limit. It parses and validates the file.
  - Errors: re-render the import card with the error list.
  - OK: render a results panel with `hx-ext="sse" sse-connect="/profile/import/{token}/sse"`, the row count, and an empty list with `sse-swap="row"`.
- `GET /profile/import/:token/sse` with `auth` only (EventSource can't set headers, same as autofill). It checks that the job belongs to the current user and streams a `row` event per result via the existing `sseEvent`, then a `close` event with a summary (added / existing / not found / errors).

**Templates:** new `web/template/profile/import.templ` (generated `_templ.go` committed)
- `ImportCard(errors)`: a short format help block with an example, a file input, and a button using `c.Card`/`c.Btn`. It is included in `profile.Show` under the theme card.
- `ImportResults(token, n)`, `ImportRow(result)` (a line with a status chip and a link to `/book/:id` when there is one) and `ImportDone(summary)`.

**Tests:**
- Table-driven `parseImportCSV` cases covering header order, BOM, missing `isbn` column, every validation rule, and duplicates.
- `lookupISBN` merge tests with fake fetchers.
- `importRow` against a temp DB (`newDB`-style helper) for new, existing and not-found books, the conflict-then-existing path, and re-running the same file.

**Docs:**
- README: tick "bulk import" and document the CSV format briefly.
- Commit this design as `docs/superpowers/specs/2026-12-03-csv-import-design.md` first.
- Per the one-feature-per-commit rule, the feature lands as one commit.

## Verification
- `go test ./...` and `make check-generated`.
- `make dev`, then log in, open Profile and upload a sample CSV mixing these rows:
  - a new ISBN
  - an ISBN of a book already in the DB
  - a bogus but checksum-valid ISBN (should be not found)
  - a `to_read` row
  - a `dropped` row
- Check that rows stream in live and the summary counts match.
- Check the books' pages show the right events and to-read state, and the new books have covers.
- Re-upload the same file: everything should show "already in library", with no duplicate events.
- Upload a file with a bad date: nothing should be written, and the errors should name the rows.
- Close the tab mid-import: no panic in the logs, and finished rows persist.

## Revision after the first build (user feedback, same day)
These changes replace the CSV-format and per-row rules above where they conflict.

User's decisions:
- **No `status` column.** Status comes from the dates. A new `drop_date` column is added.
  - `start_date` alone means reading.
  - `finish_date` means finished.
  - `drop_date` means dropped.
  - No dates means no events.
- **`to_read` is its own yes/no column.** `true`/`yes`/`1` mean true. `false`/`no`/`0` or blank mean false. Matching ignores case, and any other value makes the row invalid, so a typo is caught instead of silently meaning no.
- **Book details can be given in the CSV.** The columns are the add-book form fields: title, authors, translators, narrators, tags, summary, language, publish_date, publisher, page_count, series_name, series_number and cover_url. When creating a book they are merged over the lookup result with `mergeBooks([csv, fetched])`, so the CSV wins field by field.
- **Rows without an ISBN** are never looked up by title or author, because the edition is unknown. They are created from the CSV fields, and need a title and authors.
- **Rows with an invalid ISBN** are reported.

My calls:
- **Row problems don't reject the file.** Bad ISBN, bad date, a bad book field, both finish and drop, an end before the start, to-read while reading, or the same book twice: each becomes an `invalid` result with its reason, and the other rows import. Only file-level problems still reject the upload: empty file, no `isbn` or `title` column, broken CSV, or more than 2000 rows.
- **An unknown ISBN whose row has a title and authors** is added from the file, with a note saying so. Without them it is "not found".
- **CSV details only shape new books.** A book already in the library (shared by all users) is never modified.
- **Rows without an ISBN are deduplicated** against existing books that have no ISBN and the same title and authors, ignoring case (`GetBookIDByTitleAuthors`). This keeps re-imports idempotent without guessing an edition.
- **`to_read` together with a start date and no end date is invalid.** Recording a start takes a book off the to-read shelf.
