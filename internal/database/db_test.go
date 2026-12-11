package database

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"xiazki/internal/model"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

func newDB(t *testing.T) (*DB, uuid.UUID) {
	t.Helper()
	db, err := InitDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	u := &model.User{ID: uuid.New(), Username: "u", Password: "x", Role: model.RoleUser}
	if _, err := db.NewInsert().Model(u).Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
	return db, u.ID
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestSchemaVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.db")
	db, err := InitDB(path)
	must(t, err)
	_, err = db.Exec("PRAGMA user_version = 999")
	must(t, err)
	_ = db.Close()
	if _, err := InitDB(path); err == nil {
		t.Fatal("expected schema version mismatch error")
	}
}

func TestBookLifecycle(t *testing.T) {
	db, uid := newDB(t)
	ctx := context.Background()

	b := &model.Book{
		Title:       "A",
		ISBN13:      "9780306406157",
		Authors:     model.PeopleFromNames("Luke Smith, Jane Doe"),
		Translators: model.PeopleFromNames("Jane Doe"),
		Tags:        model.TagsFromNames("x, y"),
		Publisher:   "Pub",
		SeriesName:  "Saga",
	}
	must(t, db.InsertBook(ctx, b))

	got, err := db.GetBook(ctx, b.ID, uid)
	must(t, err)
	if model.Names(got.Authors) != "Luke Smith, Jane Doe" || model.Names(got.Translators) != "Jane Doe" || len(got.Tags) != 2 {
		t.Fatalf("unexpected relations: %q %q %d", model.Names(got.Authors), model.Names(got.Translators), len(got.Tags))
	}
	if got.Publisher != "Pub" || got.SeriesName != "Saga" || got.PublisherID == 0 || got.SeriesID == 0 {
		t.Fatalf("unexpected refs: %q %q %d %d", got.Publisher, got.SeriesName, got.PublisherID, got.SeriesID)
	}
	seriesID := got.SeriesID
	pub, books, err := db.GetPublisher(ctx, got.PublisherID, uid)
	must(t, err)
	if pub.Name != "Pub" || len(books) != 1 || books[0].ID != b.ID {
		t.Fatalf("publisher %q has %d books, want Pub with 1", pub.Name, len(books))
	}

	// duplicate ISBN is a conflict
	dup := &model.Book{Title: "B", ISBN13: "9780306406157", Authors: model.PeopleFromNames("X")}
	if err := db.InsertBook(ctx, dup); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	// update replaces fields and relations
	upd := &model.Book{ID: b.ID, Title: "A2", Authors: model.PeopleFromNames("Luke Smith, Smith Luke")}
	must(t, db.UpdateBook(ctx, upd))
	got, _ = db.GetBook(ctx, b.ID, uid)
	if got.Title != "A2" || model.Names(got.Authors) != "Luke Smith, Smith Luke" || len(got.Tags) != 0 || got.ISBN13 != "" ||
		got.Publisher != "" || got.SeriesName != "" || got.PublisherID != 0 || got.SeriesID != 0 {
		t.Fatalf("update failed: %+v", got)
	}

	// people and series are deduplicated by exact name
	b2 := &model.Book{Title: "C", Authors: model.PeopleFromNames("Luke Smith"), SeriesName: "Saga"}
	must(t, db.InsertBook(ctx, b2))
	if b2.SeriesID != seriesID {
		t.Fatalf("series id %d, want existing %d", b2.SeriesID, seriesID)
	}
	_, books, err = db.GetPerson(ctx, got.Authors[0].ID, uid)
	must(t, err)
	if len(books) != 2 {
		t.Fatalf("person has %d books, want 2", len(books))
	}

	// events and reviews; deleting the book cascades
	day := func(d int) time.Time { return time.Date(2024, 1, d, 0, 0, 0, 0, time.UTC) }
	must(t, db.InsertEvent(ctx, &model.Event{UserID: uid, BookID: b.ID, Type: model.EventReading, Date: day(5)}))
	if err := db.InsertEvent(ctx, &model.Event{UserID: uid, BookID: b.ID, Type: model.EventFinished, Date: day(1)}); !errors.Is(err, ErrEventConflict) {
		t.Fatalf("expected ErrEventConflict, got %v", err)
	}
	must(t, db.InsertEvent(ctx, &model.Event{UserID: uid, BookID: b.ID, Type: model.EventFinished, Date: day(9)}))
	must(t, db.UpsertReview(ctx, &model.Review{UserID: uid, BookID: b.ID, Rating: 8, Opinion: "good"}, true))
	must(t, db.UpsertReview(ctx, &model.Review{UserID: uid, BookID: b.ID, Rating: 6}, false))
	stats, err := db.ReviewStats(ctx, b.ID, uid)
	must(t, err)
	if stats.UserRating != 6 || stats.RatingsCount != 1 || stats.OpinionsCount != 1 || stats.RatingsSpread["6"] != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}

	books, err = db.ListBooks(ctx, uid, nil)
	must(t, err)
	i := slices.IndexFunc(books, func(x *model.Book) bool { return x.ID == b.ID })
	if len(books) != 2 || i < 0 || len(books[i].Events) != 2 {
		t.Fatalf("unexpected list: %d books", len(books))
	}
	if err := db.DeleteEvent(ctx, books[i].Events[0].ID, uuid.New()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("other user deleted event: %v", err)
	}

	_, err = db.NewUpdate().Model((*model.Book)(nil)).Set("cover = ?", "a.png").Where("id IN (?)", bun.In([]int64{b.ID, b2.ID})).Exec(ctx)
	must(t, err)
	if used, err := db.UsedCovers(ctx); err != nil || len(used) != 1 || used[0] != "a.png" {
		t.Fatalf("UsedCovers = %v, %v", used, err)
	}

	_, err = db.NewDelete().Model((*model.Book)(nil)).Where("id = ?", b.ID).Exec(ctx)
	must(t, err)
	for _, table := range []string{"events", "reviews", "book_people", "book_tags"} {
		var n int
		must(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE book_id = ?", b.ID).Scan(&n))
		if n != 0 {
			t.Errorf("%s: %d rows left after book delete", table, n)
		}
	}
}

func TestUsersAndSessions(t *testing.T) {
	db, _ := newDB(t)
	ctx := context.Background()
	admin, bob := &model.User{Username: "admin2"}, &model.User{Username: "bob"}
	must(t, db.CreateUser(ctx, admin))
	must(t, db.CreateUser(ctx, bob))
	if admin.Role != model.RoleUser { // newDB already created the first user
		t.Fatalf("role = %s", admin.Role)
	}
	if err := db.CreateUser(ctx, &model.User{Username: "bob"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate username: %v", err)
	}
	if u, err := db.UserByName(ctx, "bob"); err != nil || u.Palette != "default" || u.Mode != "auto" || u.Language != "en" {
		t.Fatalf("default theme: %+v, %v", u, err)
	}
	bob.Palette, bob.Mode, bob.Language = "gruvbox", "dark", "xx"
	must(t, db.UpdateUser(ctx, bob, "palette", "mode", "language"))
	if u, _ := db.UserByName(ctx, "bob"); u.Palette != "gruvbox" || u.Mode != "dark" || u.Language != "xx" || u.Password != bob.Password {
		t.Fatalf("theme not saved: %+v", u)
	}

	token, err := db.CreateSession(ctx, bob.ID, time.Hour)
	must(t, err)
	if u, err := db.UserBySession(ctx, token, time.Hour); err != nil || u.ID != bob.ID {
		t.Fatalf("session lookup: %v", err)
	}
	must(t, db.SetUserDisabled(ctx, bob.ID, true))
	if _, err := db.UserBySession(ctx, token, time.Hour); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("disabled user still has a session: %v", err)
	}
	must(t, db.SetUserDisabled(ctx, bob.ID, false))
	token, _ = db.CreateSession(ctx, bob.ID, time.Hour)
	if _, err := db.UserBySession(ctx, token, time.Hour); err != nil {
		t.Fatalf("re-enabled user: %v", err)
	}
	if _, err := db.UserBySession(ctx, "bogus", time.Hour); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("bogus token: %v", err)
	}
}

func newUser(t *testing.T, db *DB, name string) uuid.UUID {
	t.Helper()
	u := &model.User{ID: uuid.New(), Username: name, Password: "x", Role: model.RoleUser}
	if _, err := db.NewInsert().Model(u).Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func TestDeleteReview(t *testing.T) {
	db, uid := newDB(t)
	other := newUser(t, db, "other")
	ctx := context.Background()
	b := &model.Book{Title: "A"}
	must(t, db.InsertBook(ctx, b))
	must(t, db.UpsertReview(ctx, &model.Review{UserID: uid, BookID: b.ID, Rating: 8, Opinion: "good"}, true))
	must(t, db.UpsertReview(ctx, &model.Review{UserID: other, BookID: b.ID, Rating: 4, Opinion: "meh"}, true))

	must(t, db.DeleteReview(ctx, uid, b.ID))
	stats, err := db.ReviewStats(ctx, b.ID, uid)
	must(t, err)
	if stats.UserRating != 0 || stats.RatingsCount != 1 || stats.OpinionsCount != 1 ||
		stats.RatingsSpread["8"] != 0 || stats.RatingsSpread["4"] != 1 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	own, others, err := db.GetReviews(ctx, b.ID, uid)
	must(t, err)
	if own.Rating != 0 || own.Opinion != "" || len(others) != 1 {
		t.Fatalf("own %+v, %d others", own, len(others))
	}
	must(t, db.DeleteReview(ctx, uid, b.ID)) // nothing left to delete
}

func TestToRead(t *testing.T) {
	db, uid := newDB(t)
	other := newUser(t, db, "other")
	ctx := context.Background()
	b := &model.Book{Title: "A"}
	must(t, db.InsertBook(ctx, b))

	must(t, db.SetToRead(ctx, uid, b.ID, true))
	must(t, db.SetToRead(ctx, uid, b.ID, true)) // idempotent
	got, err := db.GetBook(ctx, b.ID, uid)
	must(t, err)
	if !got.IsToRead() {
		t.Fatal("book not on shelf")
	}
	if got, err := db.GetBook(ctx, b.ID, other); err != nil || got.IsToRead() {
		t.Fatalf("shelf leaked to other user: %v", err)
	}
	if books, err := db.ListBooks(ctx, uid, nil); err != nil || len(books) != 1 || !books[0].IsToRead() {
		t.Fatalf("ListBooks: %v", err)
	}

	must(t, db.SetToRead(ctx, uid, b.ID, false))
	must(t, db.SetToRead(ctx, uid, b.ID, false)) // idempotent
	if got, _ := db.GetBook(ctx, b.ID, uid); got.IsToRead() {
		t.Fatal("book still on shelf")
	}

	// starting the book takes it off the shelf, only for that user
	must(t, db.SetToRead(ctx, uid, b.ID, true))
	must(t, db.SetToRead(ctx, other, b.ID, true))
	must(t, db.InsertEvent(ctx, &model.Event{UserID: uid, BookID: b.ID, Type: model.EventReading, Date: time.Now()}))
	if got, _ := db.GetBook(ctx, b.ID, uid); got.IsToRead() {
		t.Fatal("reading event did not clear the shelf")
	}
	if got, _ := db.GetBook(ctx, b.ID, other); !got.IsToRead() {
		t.Fatal("reading event cleared another user's shelf")
	}

	_, err = db.NewDelete().Model((*model.Book)(nil)).Where("id = ?", b.ID).Exec(ctx)
	must(t, err)
	var n int
	must(t, db.QueryRowContext(ctx, "SELECT COUNT(*) FROM to_read").Scan(&n))
	if n != 0 {
		t.Fatalf("%d to_read rows left after book delete", n)
	}
}

func TestBookFilter(t *testing.T) {
	db, uid := newDB(t)
	other := newUser(t, db, "other")
	ctx := context.Background()
	add := func(title, authors, isbn13, tags string) int64 {
		b := &model.Book{Title: title, Authors: model.PeopleFromNames(authors), ISBN13: isbn13, Tags: model.TagsFromNames(tags)}
		if title == "Dune" {
			b.SeriesName = "Dune Chronicles"
		}
		must(t, db.InsertBook(ctx, b))
		return b.ID
	}
	dune := add("Dune", "Frank Herbert", "9780441013593", "sci-fi, Classic")
	pct := add("100% Pure", "Jane Doe", "", "")
	add("100 Years", "Gabriel García Márquez", "", "Classic, magic realism")
	reading := add("Reading One", "Jane Doe", "", "sci-fi")
	dropped := add("Dropped One", "Someone", "", "")

	day := func(d int) time.Time { return time.Date(2024, 1, d, 0, 0, 0, 0, time.UTC) }
	ev := func(u uuid.UUID, id int64, typ model.EventType, d int) {
		must(t, db.InsertEvent(ctx, &model.Event{UserID: u, BookID: id, Type: typ, Date: day(d)}))
	}
	ev(uid, dune, model.EventReading, 1)
	ev(uid, dune, model.EventFinished, 5)
	ev(uid, reading, model.EventReading, 1)
	ev(uid, dropped, model.EventReading, 1)
	ev(uid, dropped, model.EventDropped, 3)
	ev(other, pct, model.EventFinished, 2) // other user's events must not leak
	must(t, db.SetToRead(ctx, uid, pct, true))

	titles := func(f BookFilter, u uuid.UUID) []string {
		t.Helper()
		books, err := db.ListBooks(ctx, u, f.Apply(u))
		must(t, err)
		var out []string
		for _, b := range books {
			out = append(out, b.Title)
		}
		slices.Sort(out)
		return out
	}
	for _, tc := range []struct {
		f    BookFilter
		want []string
	}{
		{BookFilter{Query: "dune"}, []string{"Dune"}},                     // title, case-insensitive
		{BookFilter{Query: "herbert"}, []string{"Dune"}},                  // author
		{BookFilter{Query: "9780441013593"}, []string{"Dune"}},            // ISBN
		{BookFilter{Query: "chronicles"}, []string{"Dune"}},               // series
		{BookFilter{Query: "100%"}, []string{"100% Pure"}},                // % is literal
		{BookFilter{Query: "jane"}, []string{"100% Pure", "Reading One"}}, // shared author
		{BookFilter{Query: "  "}, []string{"100 Years", "100% Pure", "Dropped One", "Dune", "Reading One"}},
		{BookFilter{Status: "finished"}, []string{"Dune"}},
		{BookFilter{Status: "reading"}, []string{"Reading One"}},
		{BookFilter{Status: "dropped"}, []string{"Dropped One"}},
		{BookFilter{Status: "to_read"}, []string{"100% Pure"}},
		{BookFilter{Status: "unread"}, []string{"100 Years", "100% Pure"}},
		{BookFilter{Query: "jane", Status: "reading"}, []string{"Reading One"}},
		{BookFilter{Status: "bogus"}, []string{"100 Years", "100% Pure", "Dropped One", "Dune", "Reading One"}},
		{BookFilter{Query: "tag:sci-fi"}, []string{"Dune", "Reading One"}},
		{BookFilter{Query: "TAG:classic"}, []string{"100 Years", "Dune"}}, // case-insensitive
		{BookFilter{Query: "tag:classic tag:sci-fi"}, []string{"Dune"}},   // all must match
		{BookFilter{Query: "tag:classic", Status: "finished"}, []string{"Dune"}},
		{BookFilter{Query: "jane tag:sci-fi"}, []string{"Reading One"}},
		{BookFilter{Query: `tag:"magic realism"`}, []string{"100 Years"}},
		{BookFilter{Query: "tag:sci"}, nil}, // whole names only
		{BookFilter{Query: "tag:nope"}, nil},
		{BookFilter{Query: "tag:"}, []string{"100 Years", "100% Pure", "Dropped One", "Dune", "Reading One"}},
	} {
		if got := titles(tc.f, uid); !slices.Equal(got, tc.want) {
			t.Errorf("%+v: got %q, want %q", tc.f, got, tc.want)
		}
	}
	if got := titles(BookFilter{Status: "finished"}, other); !slices.Equal(got, []string{"100% Pure"}) {
		t.Errorf("other user finished: got %q", got)
	}
}

func TestUserForOIDC(t *testing.T) {
	db, err := InitDB(filepath.Join(t.TempDir(), "oidc.db"))
	must(t, err)
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	// the SSO role wins over "first user is admin"; no password
	a, err := db.UserForOIDC(ctx, "sub-a", "alice", model.RoleUser)
	must(t, err)
	if a.Role != model.RoleUser || a.Password != "" || a.OIDCSubject != "sub-a" {
		t.Fatalf("created user = %+v", a)
	}
	// same subject finds the same user, even if the username changed
	// upstream, and takes the current role
	again, err := db.UserForOIDC(ctx, "sub-a", "alice2", model.RoleAdmin)
	must(t, err)
	if again.ID != a.ID || again.Role != model.RoleAdmin {
		t.Fatalf("got %+v, want %v as admin", again, a.ID)
	}
	stored, err := db.UserByName(ctx, "alice")
	must(t, err)
	if stored.Role != model.RoleAdmin {
		t.Fatalf("stored role = %v, want admin", stored.Role)
	}
	// and loses it again
	demoted, err := db.UserForOIDC(ctx, "sub-a", "alice", model.RoleUser)
	must(t, err)
	if demoted.Role != model.RoleUser {
		t.Fatalf("role = %v, want user", demoted.Role)
	}

	// an existing password user with the same name gets linked
	b := &model.User{Username: "bob"}
	must(t, b.SetPassword("password123"))
	must(t, db.CreateUser(ctx, b))
	linked, err := db.UserForOIDC(ctx, "sub-b", "bob", model.RoleAdmin)
	must(t, err)
	if linked.ID != b.ID || linked.OIDCSubject != "sub-b" || linked.Role != model.RoleAdmin {
		t.Fatalf("linked user = %+v", linked)
	}

	// a name already linked to another subject is refused
	if _, err := db.UserForOIDC(ctx, "sub-other", "bob", model.RoleUser); !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
}

func TestGetBookIDByISBN(t *testing.T) {
	db, _ := newDB(t)
	ctx := context.Background()
	b := &model.Book{Title: "A", ISBN10: "0306406152", ISBN13: "9780306406157", Authors: model.PeopleFromNames("X")}
	must(t, db.InsertBook(ctx, b))

	for _, tt := range []struct{ isbn10, isbn13 string }{
		{"0306406152", ""}, {"", "9780306406157"}, {"0306406152", "9780306406157"},
		{"0000000000", "9780306406157"},
	} {
		id, err := db.GetBookIDByISBN(ctx, tt.isbn10, tt.isbn13)
		if err != nil || id != b.ID {
			t.Errorf("GetBookIDByISBN(%q, %q) = %d, %v; want %d", tt.isbn10, tt.isbn13, id, err, b.ID)
		}
	}
	for _, tt := range []struct{ isbn10, isbn13 string }{{"", ""}, {"0441013597", "9780441013593"}} {
		if _, err := db.GetBookIDByISBN(ctx, tt.isbn10, tt.isbn13); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("GetBookIDByISBN(%q, %q) err = %v, want sql.ErrNoRows", tt.isbn10, tt.isbn13, err)
		}
	}
}

func TestGetBookIDByTitleAuthors(t *testing.T) {
	db, _ := newDB(t)
	ctx := context.Background()
	noISBN := &model.Book{Title: "Notes", Authors: model.PeopleFromNames("Ann, Bob")}
	must(t, db.InsertBook(ctx, noISBN))
	// same title and authors, but an edition with an ISBN: never matched
	must(t, db.InsertBook(ctx, &model.Book{Title: "Lore", ISBN13: "9780306406157", Authors: model.PeopleFromNames("Ann")}))

	if id, err := db.GetBookIDByTitleAuthors(ctx, "notes", []string{"bob", "Ann"}); err != nil || id != noISBN.ID {
		t.Errorf("got %d, %v; want %d", id, err, noISBN.ID)
	}
	for _, tt := range []struct {
		title   string
		authors []string
	}{{"Notes", []string{"Ann"}}, {"Notes", []string{"Ann", "Bob", "Cy"}}, {"Other", []string{"Ann", "Bob"}}, {"Lore", []string{"Ann"}}} {
		if _, err := db.GetBookIDByTitleAuthors(ctx, tt.title, tt.authors); !errors.Is(err, sql.ErrNoRows) {
			t.Errorf("%q %q: err = %v, want sql.ErrNoRows", tt.title, tt.authors, err)
		}
	}
}

func TestListBooksOrder(t *testing.T) {
	db, uid := newDB(t)
	other := newUser(t, db, "other")
	ctx := context.Background()
	day := func(d int) time.Time { return time.Date(2024, 1, d, 0, 0, 0, 0, time.UTC) }
	ids := map[string]int64{}
	for _, title := range []string{"Dropped", "banana", "Finished old", "To read", "Reading new", "apple", "Finished new", "Reading old"} {
		b := &model.Book{Title: title}
		must(t, db.InsertBook(ctx, b))
		ids[title] = b.ID
	}
	ev := func(u uuid.UUID, title string, typ model.EventType, d int) {
		must(t, db.InsertEvent(ctx, &model.Event{UserID: u, BookID: ids[title], Type: typ, Date: day(d)}))
	}
	ev(uid, "Finished old", model.EventReading, 1)
	ev(uid, "Finished old", model.EventFinished, 5)
	ev(uid, "Finished new", model.EventReading, 6)
	ev(uid, "Finished new", model.EventFinished, 9)
	ev(uid, "Reading old", model.EventReading, 2)
	ev(uid, "Reading new", model.EventReading, 8)
	ev(uid, "Dropped", model.EventReading, 20)
	ev(uid, "Dropped", model.EventDropped, 21)
	ev(other, "banana", model.EventFinished, 30) // other user's events must not count
	must(t, db.SetToRead(ctx, uid, ids["To read"], true))

	books, err := db.ListBooks(ctx, uid, nil)
	must(t, err)
	var got []string
	for _, b := range books {
		got = append(got, b.Title)
	}
	want := []string{"Reading new", "Reading old", "Finished new", "Finished old", "To read", "apple", "banana", "Dropped"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestGetSeries(t *testing.T) {
	db, uid := newDB(t)
	ctx := context.Background()
	var seriesID int64
	for _, b := range []*model.Book{
		{Title: "a unnumbered", SeriesName: "Saga"},
		{Title: "b second", SeriesName: "Saga", SeriesNumber: 2},
		{Title: "c first", SeriesName: "Saga", SeriesNumber: 1},
		{Title: "d other", SeriesName: "Other"},
	} {
		must(t, db.InsertBook(ctx, b))
		if b.SeriesName == "Saga" {
			seriesID = b.SeriesID
		}
	}
	s, books, err := db.GetSeries(ctx, seriesID, uid)
	must(t, err)
	var got []string
	for _, b := range books {
		got = append(got, b.Title)
	}
	want := []string{"c first", "b second", "a unnumbered"}
	if s.Name != "Saga" || !slices.Equal(got, want) {
		t.Errorf("series %q: got %q, want %q", s.Name, got, want)
	}
}

func TestSuggest(t *testing.T) {
	db, _ := newDB(t)
	ctx := context.Background()
	add := func(authors, translators, tags, series string) {
		must(t, db.InsertBook(ctx, &model.Book{
			Title: "T", Authors: model.PeopleFromNames(authors), Translators: model.PeopleFromNames(translators),
			Tags: model.TagsFromNames(tags), SeriesName: series, Publisher: "Wydawnictwo Literackie",
		}))
	}
	add("Ann Smith, Bob Annan", "", "fantasy", "Saga")
	add("Bob Annan", "Joanna Kowalska", "fantasy, sf", "Saga")
	add("Zed", "", "", "Annals")
	// Orphaned names (no books) are never suggested.
	_, err := db.NewInsert().Model(&model.Person{Name: "Annie Orphan"}).Exec(ctx)
	must(t, err)

	names := func(field, term string, exclude ...string) []string {
		t.Helper()
		got, err := db.Suggest(ctx, field, term, exclude, 8)
		must(t, err)
		var out []string
		for _, s := range got {
			out = append(out, s.Name)
		}
		return out
	}
	for _, tc := range []struct {
		field, term string
		exclude     []string
		want        []string
	}{
		// prefix first, then most used; case-insensitive
		{"authors", "ann", nil, []string{"Ann Smith", "Bob Annan", "Joanna Kowalska"}},
		{"authors", "ann", []string{"Ann Smith"}, []string{"Bob Annan", "Joanna Kowalska"}},
		{"translators", "kow", nil, []string{"Joanna Kowalska"}},
		{"tags", "a", nil, []string{"fantasy"}},
		{"series_name", "ann", nil, []string{"Annals"}},
		{"series_name", "a", nil, []string{"Annals", "Saga"}},
		{"publisher", "lit", nil, []string{"Wydawnictwo Literackie"}},
		{"authors", "%", nil, nil}, // LIKE wildcards are literal
	} {
		if got := names(tc.field, tc.term, tc.exclude...); !slices.Equal(got, tc.want) {
			t.Errorf("%s %q %q: got %q, want %q", tc.field, tc.term, tc.exclude, got, tc.want)
		}
	}
	if got, _ := db.Suggest(ctx, "series_name", "saga", nil, 8); len(got) != 1 || got[0].Books != 2 {
		t.Errorf("series count: %+v", got)
	}
	if _, err := db.Suggest(ctx, "title", "x", nil, 8); err == nil {
		t.Error("unknown field: want error")
	}
}

func TestRename(t *testing.T) {
	db, uid := newDB(t)
	ctx := context.Background()
	a := &model.Book{Title: "A", Authors: model.PeopleFromNames("Tolkien, J.R.R. Tolkien"), Publisher: "Unwin", SeriesName: "LotR"}
	b := &model.Book{Title: "B", Authors: model.PeopleFromNames("J. R. R. Tolkien"), Publisher: "Allen", SeriesName: "Lord of the Rings"}
	must(t, db.InsertBook(ctx, a))
	must(t, db.InsertBook(ctx, b))
	a, _ = db.GetBook(ctx, a.ID, uid)
	b, _ = db.GetBook(ctx, b.ID, uid)
	tolkien, jrr, spaced := a.Authors[0].ID, a.Authors[1].ID, b.Authors[0].ID

	// a free name just renames
	id, err := db.Rename(ctx, PersonNames, tolkien, "John Tolkien", false)
	must(t, err)
	if name, _ := db.EntryName(ctx, PersonNames, tolkien); id != tolkien || name != "John Tolkien" {
		t.Fatalf("rename: id %d name %q", id, name)
	}

	// a taken name needs combine; nothing changes without it
	var taken *NameTakenError
	_, err = db.Rename(ctx, PersonNames, spaced, "J.R.R. Tolkien", false)
	if !errors.As(err, &taken) || taken.Books != 1 || taken.OwnBooks != 1 {
		t.Fatalf("want NameTakenError{1, 1}, got %v %+v", err, taken)
	}
	if name, _ := db.EntryName(ctx, PersonNames, spaced); name != "J. R. R. Tolkien" {
		t.Fatalf("changed without combine: %q", name)
	}

	// combining people moves credits, dropping one the target already has
	id, err = db.Rename(ctx, PersonNames, spaced, "J.R.R. Tolkien", true)
	must(t, err)
	if id != jrr {
		t.Fatalf("combined into %d, want %d", id, jrr)
	}
	if _, err := db.EntryName(ctx, PersonNames, spaced); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("old person still there: %v", err)
	}
	_, books, err := db.GetPerson(ctx, jrr, uid)
	must(t, err)
	if len(books) != 2 {
		t.Fatalf("combined person has %d books, want 2", len(books))
	}
	_, err = db.Rename(ctx, PersonNames, tolkien, "J.R.R. Tolkien", true)
	must(t, err)
	got, _ := db.GetBook(ctx, a.ID, uid)
	if model.Names(got.Authors) != "J.R.R. Tolkien" {
		t.Fatalf("authors after combining co-authors: %q", model.Names(got.Authors))
	}

	// publishers and series move their books
	for _, c := range []struct {
		k        NameKind
		from, to int64
		name     string
	}{
		{PublisherNames, b.PublisherID, a.PublisherID, "Unwin"},
		{SeriesNames, b.SeriesID, a.SeriesID, "LotR"},
	} {
		id, err := db.Rename(ctx, c.k, c.from, c.name, true)
		must(t, err)
		if id != c.to {
			t.Fatalf("%s: combined into %d, want %d", c.k.table, id, c.to)
		}
		if _, err := db.EntryName(ctx, c.k, c.from); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("%s: old entry still there: %v", c.k.table, err)
		}
	}
	got, _ = db.GetBook(ctx, b.ID, uid)
	if got.Publisher != "Unwin" || got.SeriesName != "LotR" {
		t.Fatalf("book refs after combining: %q %q", got.Publisher, got.SeriesName)
	}

	if _, err := db.Rename(ctx, SeriesNames, 999, "x", false); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing entry: %v", err)
	}
}

func TestFinishedReads(t *testing.T) {
	db, uid := newDB(t)
	other := newUser(t, db, "other")
	ctx := context.Background()
	day := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		must(t, err)
		return d
	}

	first, err := db.FirstFinish(ctx, uid)
	must(t, err)
	if !first.IsZero() {
		t.Fatalf("FirstFinish with no events = %v", first)
	}

	a := &model.Book{Title: "A", PageCount: 300}
	b := &model.Book{Title: "B"} // no page count
	c := &model.Book{Title: "C", PageCount: 100}
	for _, bk := range []*model.Book{a, b, c} {
		must(t, db.InsertBook(ctx, bk))
	}
	events := []*model.Event{
		{UserID: uid, BookID: a.ID, Type: model.EventFinished, Date: day("2026-03-31").Add(22 * time.Hour)},
		{UserID: uid, BookID: b.ID, Type: model.EventFinished, Date: day("2025-12-01")},
		{UserID: uid, BookID: c.ID, Type: model.EventDropped, Date: day("2026-02-01")},
		{UserID: other, BookID: c.ID, Type: model.EventFinished, Date: day("2026-02-01")},
	}
	for _, e := range events {
		must(t, db.InsertEvent(ctx, e))
	}

	reads, err := db.FinishedReads(ctx, uid, day("2026-01-01"), day("2026-03-31"))
	must(t, err)
	if len(reads) != 1 || reads[0].Pages != 300 {
		t.Fatalf("2026 Q1 reads = %+v", reads)
	}
	reads, err = db.FinishedReads(ctx, uid, day("2025-01-01"), day("2026-12-31"))
	must(t, err)
	if len(reads) != 2 || reads[0].Pages != 0 || !reads[0].Date.Equal(day("2025-12-01")) {
		t.Fatalf("all reads = %+v", reads)
	}

	first, err = db.FirstFinish(ctx, uid)
	must(t, err)
	if !first.Equal(day("2025-12-01")) {
		t.Fatalf("FirstFinish = %v", first)
	}
}
