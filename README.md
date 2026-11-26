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
- [ ] quotes
- [ ] bulk import
- [ ] dark mode and color schemes
- [ ] i18n, l10n (translations basically)
- [ ] docker
- [ ] marking books as *to read*
- [ ] advanced search features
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
