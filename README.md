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
