# xiazki

Lightweight, self-hosted application for tracking books.

## Why?
I started reading books, and thought it would be great to keep track of them.
I tried goodreads and hated it. Then self-hosting came to mind.
There are a few apps which do this, most notably
[jelu](https://github.com/bayang/jelu). It works, but has its issues: it's
slow, its design is questionable, and it uses a lot of memory.
Therefore, I decided to make *xiazki*. It currently is not ideal and lacks
features, but at least it deals with the aforementioned problems :-).

## Features:
- [x] password authentication
- [x] SSO via OpenID Connect ([Authelia](https://www.authelia.com/), ...)
- [x] listing books
- [x] adding books
- [x] editing books
- [x] getting book metadata from ISBN or title ([Biblioteka Narodowa](https://data.bn.org.pl/), [lubimyczytac](https://lubimyczytac.pl/), [Hardcover](https://hardcover.app/) (with an API key), [googlebooks](https://books.google.com/), [openlibrary](https://openlibrary.org/))
- [x] events (*reading*/*finished*/*dropped*)
- [x] book reviews
- [x] dark mode and color schemes
- [x] docker
- [x] marking books as *to read*
- [ ] quotes
- [x] bulk import of reading history from CSV (Profile → Import, see below)
- [ ] i18n, l10n (translations basically)
  - plan: English and Polish first, using
    [ctxi18n](https://github.com/invopop/ctxi18n) with one YAML file per
    language (`locales/<lang>.yaml`), so adding a language only means adding
    a file. Templates call `i18n.T(ctx, "key")`; a test checks every locale
    has every key. Language is a per-user setting (`auto`/`en`/`pl`, `auto`
    follows the browser's `Accept-Language`). Typed Go accessors generated
    from `en.yaml` may come later for compile-time key checks.
- [x] searching by tag (`tag:fiction`, `tag:"science fiction"`)
- [ ] tag suggestions while typing a `tag:` term in the search box
  - plan: a short, scrollable list of matching tags (with book counts) under
    the search box, picked with the mouse or Up/Down + Enter
- [ ] deleting your own review (now it can only be edited)
- [ ] documentation

The unfulfilled fields in the TODO list are sorted by priority, although it
doesn't mean, they will be done in this order.

## Screenshots
Book Details
![Book Details](./screenshots/details.png "Book Details")
Book List
![Book List](./screenshots/list.png "Book List")
Add Book
![Add Book](./screenshots/add_book.png "Add Book")
Author
![Author](./screenshots/author.png "Author")
Auto fill
![Auto fill](./screenshots/autofill.png "Auto fill")
Auto fill Results
![Auto fill Results](./screenshots/autofill_results.png "Auto fill Results")
Profile
![Profile](./screenshots/profile.png "Profile")
Login
![Login](./screenshots/login.png "Login")
Register
![Register](./screenshots/register.png "Register")

## Importing reading history

Profile → **Import reading history** takes a CSV file and adds its books to
the library together with your reading dates. It's meant for moving over
from another app. Export your data there, rename the columns to the ones
below, and upload.

### Quick example

```csv
isbn,title,authors,start_date,finish_date,drop_date,to_read
9780441172719,,,2023-01-02,2023-01-15,,
9780593099322,,,2024-03-01,,,
9780765326355,,,,,,true
,My Grandma's Recipes,Jane Doe,2021-06-01,,2021-07-01,
```

What each row does:
1. Looks up Dune by ISBN, adds it, and records that you read it from
   2 to 15 January 2023.
2. Adds the book and marks it as currently being read since 1 March 2024.
3. Adds the book and puts it on your to-read shelf.
4. Has no ISBN, so nothing is looked up. The book is created from the title
   and author, and marked as dropped.

### File format

- Plain CSV: comma separated, UTF-8 (a BOM is fine). Use double quotes around
  values that contain commas or newlines, and `""` for a quote inside a
  quoted value.
- The **first row is the header** and names the columns. Names are
  case-insensitive and can come in any order.
- **Columns you don't need can be left out.** Unknown columns (`notes`,
  `shelves`, …) are ignored, so an export usually only needs its columns
  renamed. If a column name appears twice, the first one is used.
- The header must have an `isbn` or a `title` column.
- At most **2000 books** and **1 MB** per file. Split bigger libraries into
  several files.

### Columns

**Identifying the book**

| Column | Format | Notes |
|---|---|---|
| `isbn` | ISBN-10 or ISBN-13 | Hyphens and spaces are ignored (`978-0-441-17271-9`). An ISBN-10 check digit `X` must be uppercase. The checksum must be valid, otherwise the row is invalid. |

**Book details** (all optional). These are the same fields as the add-book form:

| Column | Format |
|---|---|
| `title` | text |
| `authors` | comma-separated names, e.g. `"Terry Pratchett, Neil Gaiman"` (quote it in the CSV) |
| `translators`, `narrators` | comma-separated names |
| `tags` | comma-separated, e.g. `"fantasy, humour"` |
| `summary` | text |
| `language` | language code, as on the add-book form |
| `publisher` | text |
| `publish_date` | `YYYY`, `YYYY-MM` or `YYYY-MM-DD`; `Jan 2, 2006`, `2 January 2006`, `01/02/2006` (month first) and `2006/01/02` are also understood |
| `page_count` | whole number |
| `series_name` | text |
| `series_number` | whole number |
| `cover_url` | `http(s)` link to an image, downloaded on import |

**Your reading**

| Column | Format | Meaning |
|---|---|---|
| `start_date` | `YYYY-MM-DD` | when you started reading |
| `finish_date` | `YYYY-MM-DD` | when you finished |
| `drop_date` | `YYYY-MM-DD` | when you gave up |
| `to_read` | `true`/`yes`/`1` or `false`/`no`/`0` (any case); blank means false | put the book on your to-read shelf; any other value makes the row invalid |
| `rating` | whole number from `1` to `10`; blank means unrated | your rating, out of 10 stars |
| `review` | text | your review |

A rating or review you already have for the book is kept. The file's is
only used where you have none.

Reading dates must be exactly `YYYY-MM-DD`. Unlike `publish_date`, other
spellings are not accepted.

### Where book details come from

- **With an ISBN:** if the library already has the book, it's used as it is
  and the file's book details are ignored. Books are shared by all users, so
  an import never changes them. Otherwise the ISBN is looked up in every
  source (Biblioteka Narodowa, Lubimyczytać, Hardcover, Google Books, Open
  Library), like autofill does, and the cover is downloaded. If no source
  has a cover, Amazon's image server is tried as a last resort (also in
  autofill):
  - Book details in the file **take priority** over what the sources found,
    field by field. Fields you leave empty are filled from the sources.
  - The book keeps **your** ISBN, even if a source answers with another
    edition's.
  - If no source knows the ISBN but the file has `title` and `authors`, the
    book is added from the file alone, with the note "not found online,
    details from the file".
  - If no source knows it and the file lacks them, the row is reported as
    **not found** and skipped. If a source knows it but there's still no
    title or author, it's reported as **incomplete metadata** and skipped.
- **Without an ISBN:** nothing is looked up, because the edition is unknown
  and a title search could pick the wrong one. The book is created from the
  file, so `title` and `authors` are required. If the library already has a
  book **without an ISBN** with the same title and authors (ignoring case),
  that book is used instead of creating a duplicate.

### Reading status

The status follows from the dates you give:

| Dates given | Result |
|---|---|
| none | the book is only added to the library |
| `start_date` | currently reading |
| `finish_date` (with or without `start_date`) | finished |
| `drop_date` (with or without `start_date`) | dropped |
| `finish_date` and `drop_date` | invalid row |

`to_read` combines with these:
- **No dates + `to_read`:** the book goes on your to-read shelf.
- **Finished or dropped + `to_read`:** allowed, e.g. for a re-read. You get
  the events, and the book on the shelf.
- **Only `start_date` + `to_read`:** invalid. Starting a book takes it off
  the to-read shelf.

Dates are recorded the same way as **Add event** on a book page. You have at
most one start and one end per book, so a date in the file replaces the one
you had. A start date takes the book off your to-read shelf.

### Empty cells

An empty cell means "the file says nothing about this", the same as leaving
the column out:

- **Book details:** filled from the sources. An empty cell can't erase what a
  source found, and `page_count` `0` counts as empty.
- **Dates:** no event. Existing events are never deleted.
- **`to_read`:** same as `no`. Neither one takes a book off a shelf it's
  already on.
- **Missing cells at the end of a short row:** count as empty.
- **Rows where every cell is empty:** skipped silently.

### Results and errors

The file is read first. It's rejected as a whole only if it can't be imported
at all: it's empty, it isn't valid CSV, it has no `isbn` or `title` column,
or it has too many rows.

Otherwise books are imported a few at a time, and each row's result appears
as it finishes, numbered by its line in the file:

| Result | Meaning |
|---|---|
| added | a new book was added |
| already in library | the book existed; only your dates and shelf were recorded |
| not found | no source knows the ISBN and the file lacks title and authors |
| incomplete metadata | the sources lack a title or author, and so does the file |
| invalid | the row itself is wrong; the reason is shown and nothing is imported for it |
| error | the dates conflict with ones you already have (e.g. an end before your recorded start), or something failed |

A row is invalid when it has:
- an invalid ISBN, or no ISBN and no title and authors
- a badly formatted date, number or `cover_url`
- an end date before the start date
- both `finish_date` and `drop_date`
- `to_read` while being read, or a `to_read` value other than true, false,
  yes, no, 1, 0 or blank
- the same book as an earlier row (an ISBN-10 and ISBN-13 of one edition
  count as the same)

Fix the reported rows and upload the file again. Rows that were already
imported come back as **already in library** and nothing is duplicated.
Closing the page stops the import, and the rows done so far stay imported.

### Converting from Goodreads

A Goodreads export (*My Books → Import and export*) can be converted with a
spreadsheet:

- Rename `ISBN13` to `isbn`. Goodreads writes it as `="9780441172719"`, so
  strip the `="` and `"`.
- Rename `Date Read` to `finish_date`, and change its `2023/01/15` to
  `2023-01-15`.
- Set `to_read` to `true` where `Exclusive Shelf` is `to-read`.
- Rename `My Rating` to `rating` and double it, since Goodreads rates out
  of 5. Its `0` means unrated, so leave those blank.
- Rename `My Review` to `review`.
- Keep `Title` and `Author` (renamed `authors`) for books without an ISBN.

Goodreads doesn't export start dates.

## Building
- go 1.27

```sh
make xiazki # or: go build ./cmd/xiazki
```

Generated code (`*_templ.go`, `web/static/css/tailwind.css`) is committed, so
building needs nothing but Go. Static files are embedded, so the resulting
binary is all you need to ship.

## Docker
```sh
cp .env.example .env   # then edit
mkdir -p data          # else Docker creates it owned by root
docker compose up -d
```

The database and covers are kept in `./data` (mounted at `/data`). Configuration
is via `XIAZKI_*` environment variables, all listed with their values in
`.env.example`; compose reads them from `.env`. `XIAZKI_MODE=prod` (the default in
the image) marks cookies as `Secure` and logs JSON, so put it behind an HTTPS
reverse proxy; to try it over plain HTTP, run with `XIAZKI_MODE=dev`. The
container runs as `user: "1000:1000"` (set in `compose.yaml`) so it can write
to `./data` and the files stay owned by you; change it if your `id -u`/`id -g`
differ.

## SSO (Authelia)
Sign-in through any OpenID Connect provider is enabled by setting (in `.env`):

```sh
XIAZKI_OIDC_ISSUER=https://auth.example.com
XIAZKI_OIDC_CLIENT_ID=...
XIAZKI_OIDC_CLIENT_SECRET=...
XIAZKI_OIDC_REDIRECT_URL=https://<your-instance>/auth/oidc/callback
XIAZKI_OIDC_ADMIN_GROUP=admin # optional, default admin
XIAZKI_OIDC_USER_GROUP=user   # optional, default user
```

SSO then replaces passwords: the login page only offers *Sign in with SSO*,
and password login, registration, changing passwords and creating users from
the admin page are gone (unset `XIAZKI_OIDC_ISSUER` to get them back). The
provider's `groups` claim decides access on every login: members of
`XIAZKI_OIDC_ADMIN_GROUP` are admins, members of `XIAZKI_OIDC_USER_GROUP`
regular users, anyone else is turned away. On first SSO login the user is linked to the local account with the
same username, or a new account is created. Authelia client config:

```yaml
identity_providers:
  oidc:
    clients:
      - client_id: xiazki
        client_name: xiazki
        client_secret: '$pbkdf2-sha512$...' # digest of XIAZKI_OIDC_CLIENT_SECRET
        redirect_uris: ['https://books.example.com/auth/oidc/callback']
        scopes: [openid, profile, groups]
        authorization_policy: two_factor
        require_pkce: true
        pkce_challenge_method: S256
        token_endpoint_auth_method: client_secret_basic
```

## Developing
- go 1.27
- node/npm

[templ](https://templ.guide) and [air](https://github.com/air-verse/air) are
pinned as Go tools in `go.mod` (run via `go tool`), so no separate install is
needed.

```sh
make dev
```

Then open http://localhost:7331 (templ's live-reload proxy in front of :8080).

`make dev` regenerates templates and CSS as you edit. Outside of it, run
`make generate` after changing `.templ` files or Tailwind classes and commit
the output; `make check-generated` fails if the committed output is stale.

On a fresh database, `make seed` adds a `dev`/`dev` admin, ~30 real books
(fetched by ISBN from `cmd/seed/isbns.txt`, with covers) and some reading
activity. It refuses to run with `XIAZKI_MODE=prod` or on a non-empty database.
