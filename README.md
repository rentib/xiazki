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
- [x] listing books
- [x] adding books
- [x] editing books
- [x] getting book metadata from ISBN ([openlibrary](https://openlibrary.org/), [googlebooks](https://books.google.com/))
- [x] events (*reading*/*finished*/*dropped*)
- [x] book reviews
- [x] dark mode and color schemes
- [x] docker
- [x] marking books as *to read*
- [ ] quotes
- [ ] bulk import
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
- [ ] OAuth/LDAP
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

## Building
- go 1.26
- node/npm (for the tailwind CLI)

```sh
make xiazki
```

## Docker
```sh
docker compose up -d
```

The image keeps the database and covers in the `/data` volume. Configuration
is via environment variables (`REGISTRATION=open`, `GOOGLE_BOOKS_API_KEY`,
`ADDR`, `DB_PATH`, `COVERS_DIR`). `APP_ENV=prod` (the default in the image)
marks cookies as `Secure`, so put it behind an HTTPS reverse proxy; to try it
over plain HTTP, run with `APP_ENV=dev`.

## Developing
- go 1.26
- node/npm

[templ](https://templ.guide) and [air](https://github.com/air-verse/air) are
pinned as Go tools in `go.mod` (run via `go tool`), so no separate install is
needed.

```sh
make dev
```

Then open http://localhost:7331 (templ's live-reload proxy in front of :8080).

On a fresh database, `make seed` adds a `dev`/`dev` admin, ~30 real books
(fetched by ISBN from `cmd/seed/isbns.txt`, with covers) and some reading
activity. It refuses to run with `APP_ENV=prod` or on a non-empty database.
