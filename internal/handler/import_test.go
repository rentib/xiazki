package handler

import (
	"cmp"
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"xiazki/internal/covers"
	"xiazki/internal/database"
	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
	"xiazki/web/template/add_book"
	"xiazki/web/template/profile"

	"github.com/google/uuid"
)

func TestParseImportCSV(t *testing.T) {
	day := func(s string) time.Time { return must(time.Parse(dateLayout, s)) }
	ok := func(lines ...importLine) []importLine { return lines }
	tests := []struct {
		name    string
		csv     string
		want    []importLine // compared on the fields set here
		wantErr string       // substring of the file error
	}{
		{"columns in any order, extra ignored, BOM",
			"\ufeffDrop_Date,Notes,finish_date,ISBN,start_date,to_read\n,x,2023-01-15,978-0-441-17271-9,2023-01-02,\n2023-05-01,,,9780306406157,,\n",
			ok(importLine{Line: 2, RawISBN: "978-0-441-17271-9", ISBN: "9780441172719", Start: day("2023-01-02"), Finish: day("2023-01-15")},
				importLine{Line: 3, RawISBN: "9780306406157", ISBN: "9780306406157", Drop: day("2023-05-01")}), ""},
		{"to_read values and no dates", "isbn,to_read\n9780306406157,yes\n9780441172719,FALSE\n0765326353,True\n",
			ok(importLine{Line: 2, RawISBN: "9780306406157", ISBN: "9780306406157", ToRead: true},
				importLine{Line: 3, RawISBN: "9780441172719", ISBN: "9780441172719"},
				importLine{Line: 4, RawISBN: "0765326353", ISBN: "0765326353", ToRead: true}), ""},
		{"book details, no ISBN", "title,authors,page_count\nNotes,\"Ann, Bob\",120\n",
			ok(importLine{Line: 2, Book: add_book.BookFormValues{Title: "Notes", Authors: "Ann, Bob", PageCount: "120"}}), ""},
		{"rating and review", "isbn,rating,review\n9780306406157,10,\"Great, really\"\n9780441172719,,\n",
			ok(importLine{Line: 2, RawISBN: "9780306406157", ISBN: "9780306406157", Rating: 10, Opinion: "Great, really"},
				importLine{Line: 3, RawISBN: "9780441172719", ISBN: "9780441172719"}), ""},
		{"blank rows skipped", "isbn,title\n,\n9780306406157,\n",
			ok(importLine{Line: 3, RawISBN: "9780306406157", ISBN: "9780306406157"}), ""},

		{"invalid ISBN", "isbn\n9780306406158\n", ok(importLine{Line: 2, Err: `invalid ISBN "9780306406158"`}), ""},
		{"no ISBN, no authors", "isbn,title\n,Notes\n", ok(importLine{Line: 2, Err: "title and authors are needed"}), ""},
		{"bad book field", "isbn,page_count\n9780306406157,-3\n", ok(importLine{Line: 2, Err: "page_count: must be"}), ""},
		{"bad date", "isbn,start_date\n9780306406157,2023/01/02\n", ok(importLine{Line: 2, Err: "invalid start_date"}), ""},
		{"finished and dropped", "isbn,finish_date,drop_date\n9780306406157,2023-01-01,2023-01-02\n",
			ok(importLine{Line: 2, Err: "both finished and dropped"}), ""},
		{"end before start", "isbn,start_date,drop_date\n9780306406157,2023-02-01,2023-01-01\n",
			ok(importLine{Line: 2, Err: "drop_date is before start_date"}), ""},
		{"reading and to-read", "isbn,start_date,to_read\n9780306406157,2023-02-01,yes\n",
			ok(importLine{Line: 2, Err: "can't be on the to-read shelf"}), ""},
		{"bad to_read", "isbn,to_read\n9780306406157,maybe\n", ok(importLine{Line: 2, Err: `to_read "maybe" is not true`}), ""},
		{"rating 0", "isbn,rating\n9780306406157,0\n", ok(importLine{Line: 2, Err: `rating "0" is not a whole number`}), ""},
		{"rating 11", "isbn,rating\n9780306406157,11\n", ok(importLine{Line: 2, Err: `rating "11"`}), ""},
		{"rating 4.5", "isbn,rating\n9780306406157,4.5\n", ok(importLine{Line: 2, Err: `rating "4.5"`}), ""},
		{"rating text", "isbn,rating\n9780306406157,abc\n", ok(importLine{Line: 2, Err: `rating "abc"`}), ""},
		{"same book twice", "isbn,title,authors\n9780441172719,,\n0441172717,,\n,Notes,\"Ann, Bob\"\n,notes,\"bob,ann\"\n",
			ok(importLine{Line: 2}, importLine{Line: 3, Err: "same book as line 2"},
				importLine{Line: 4}, importLine{Line: 5, Err: "same book as line 4"}), ""},

		{"empty file", "", nil, "empty"},
		{"no isbn or title column", "authors\nX\n", nil, `"isbn" or a "title" column`},
		{"header only", "isbn\n", nil, "no books"},
		{"bad quoting", "isbn\n\"978\"0306406157\n", nil, "Line 2"},
	}
	for _, tt := range tests {
		got, errs := parseImportCSV(context.Background(), strings.NewReader(tt.csv))
		if tt.wantErr != "" {
			if len(errs) != 1 || !strings.Contains(errs[0], tt.wantErr) || got != nil {
				t.Errorf("%s: errs = %q, want one containing %q", tt.name, errs, tt.wantErr)
			}
			continue
		}
		if len(errs) > 0 || len(got) != len(tt.want) {
			t.Errorf("%s: got %d rows, errs %q; want %d rows", tt.name, len(got), errs, len(tt.want))
			continue
		}
		for i, w := range tt.want {
			g := got[i]
			if w.Err != "" || g.Err != "" {
				if w.Err == "" || !strings.Contains(g.Err, w.Err) || g.Line != w.Line {
					t.Errorf("%s: row %d: line %d err %q, want line %d err containing %q", tt.name, i, g.Line, g.Err, w.Line, w.Err)
				}
				continue
			}
			if w.ISBN == "" && w.Book == (add_book.BookFormValues{}) { // only checking the row is valid
				w.RawISBN, w.ISBN, w.Book = g.RawISBN, g.ISBN, g.Book
			}
			if g != w {
				t.Errorf("%s: row %d:\n got %+v\nwant %+v", tt.name, i, g, w)
			}
		}
	}
}

func TestParseImportCSVTooMany(t *testing.T) {
	var b strings.Builder
	b.WriteString("isbn\n")
	for range maxImportRows + 1 {
		b.WriteString("9780306406157\n")
	}
	if _, errs := parseImportCSV(context.Background(), strings.NewReader(b.String())); len(errs) != 1 || !strings.Contains(errs[0], "Too many") {
		t.Errorf("errs = %q", errs)
	}
}

type fakeFetcher struct {
	books map[string]*model.Book // by ISBN
	err   error                  // returned for ISBNs not in books
}

func (f fakeFetcher) Name() string { return "fake" }

func (f fakeFetcher) GetISBN(ctx context.Context, isbn string) (*model.Book, error) {
	if b, ok := f.books[isbn]; ok {
		c := *b
		return &c, nil
	}
	return nil, cmp.Or(f.err, httpjson.ErrNotFound)
}

const isbnDune = "9780441172719"

// fakeCoverFinder has covers by ISBN-13 and counts its calls.
type fakeCoverFinder struct {
	covers map[string]string
	calls  *atomic.Int32
}

func (f fakeCoverFinder) CoverURL(ctx context.Context, isbn string) (string, error) {
	f.calls.Add(1)
	if u, ok := f.covers[isbn]; ok {
		return u, nil
	}
	return "", httpjson.ErrNotFound
}

func TestLookupISBN(t *testing.T) {
	ctx := context.Background()
	trusted := fakeFetcher{books: map[string]*model.Book{isbnDune: {Title: "Diuna"}}}
	other := fakeFetcher{books: map[string]*model.Book{isbnDune: {Title: "Dune", PageCount: 412, Authors: model.PeopleFromNames("Frank Herbert")}}}
	broken := fakeFetcher{err: errors.New("boom")}

	b, err := lookupISBN(ctx, []Fetcher{broken, trusted, other}, nil, isbnDune)
	if err != nil {
		t.Fatal(err)
	}
	if b.Title != "Diuna" || b.PageCount != 412 || model.Names(b.Authors) != "Frank Herbert" {
		t.Errorf("merged %+v", b)
	}
	if b.ISBN10 != "0441172717" || b.ISBN13 != isbnDune {
		t.Errorf("ISBNs not filled: %q %q", b.ISBN10, b.ISBN13)
	}
	var calls atomic.Int32
	finder := fakeCoverFinder{covers: map[string]string{isbnDune: "https://amazon/dune.jpg"}, calls: &calls}
	if _, err := lookupISBN(ctx, []Fetcher{broken, fakeFetcher{}}, finder, isbnDune); !errors.Is(err, httpjson.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("cover finder asked %d times for an unknown ISBN", n)
	}
}

func TestLookupISBNCover(t *testing.T) {
	ctx := context.Background()
	var calls atomic.Int32
	finder := fakeCoverFinder{covers: map[string]string{isbnDune: "https://amazon/dune.jpg"}, calls: &calls}
	bare := fakeFetcher{books: map[string]*model.Book{isbnDune: {Title: "Dune"}}}
	withCover := fakeFetcher{books: map[string]*model.Book{isbnDune: {Title: "Dune", CoverURL: "https://ol/dune.jpg"}}}

	if b, err := lookupISBN(ctx, []Fetcher{bare}, finder, isbnDune); err != nil || b.CoverURL != "https://amazon/dune.jpg" {
		t.Errorf("no source cover: cover = %q, err = %v", b.CoverURL, err)
	}
	calls.Store(0)
	if b, err := lookupISBN(ctx, []Fetcher{bare, withCover}, finder, isbnDune); err != nil || b.CoverURL != "https://ol/dune.jpg" || calls.Load() != 0 {
		t.Errorf("source cover: cover = %q, err = %v, finder calls = %d", b.CoverURL, err, calls.Load())
	}
}

func newImportHandler(t *testing.T, fetchers ...Fetcher) (*Handler, uuid.UUID) {
	t.Helper()
	db, err := database.InitDB(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store, err := covers.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	u := &model.User{ID: uuid.New(), Username: "u", Password: "x", Role: model.RoleUser}
	if _, err := db.NewInsert().Model(u).Exec(context.Background()); err != nil {
		t.Fatal(err)
	}
	return &Handler{db: db, covers: store, fetcher: fetchers}, u.ID
}

func TestImportOne(t *testing.T) {
	ctx := context.Background()
	const isbnNoAuthor, isbnOther, isbnUnknown = "9780306406157", "9780765326355", "9780141036144"
	h, uid := newImportHandler(t, fakeFetcher{books: map[string]*model.Book{
		isbnDune:     {Title: "Dune", Publisher: "Ace", PageCount: 412, Authors: model.PeopleFromNames("Frank Herbert")},
		isbnNoAuthor: {Title: "Anonymous"},
		// the source answers with another edition's ISBN
		isbnOther: {Title: "Kings", ISBN10: "0441172717", ISBN13: isbnDune, Authors: model.PeopleFromNames("B. S.")},
	}})
	day := func(s string) time.Time { return must(time.Parse(dateLayout, s)) }
	parse := func(line int, fields map[string]string) importLine {
		return parseImportRow(ctx, line, func(c string) string { return fields[c] })
	}
	get := func(id int64) *model.Book { return must(h.db.GetBook(ctx, id, uid)) }
	check := func(name string, res profile.ImportResult, want profile.ImportOutcome) {
		t.Helper()
		if res.Outcome != want {
			t.Fatalf("%s: %+v, want %s", name, res, want)
		}
	}

	// the file's details win over the source's, the rest is filled in
	finished := parse(2, map[string]string{"isbn": isbnDune, "title": "Diuna", "tags": "sf",
		"start_date": "2023-01-02", "finish_date": "2023-01-15"})
	res := h.importOne(ctx, uid, finished)
	check("first import", res, profile.ImportAdded)
	if res.Level() != profile.ImportOK {
		t.Errorf("first import: level %d, want OK", res.Level())
	}
	id := res.BookID
	if b := get(id); b.Title != "Diuna" || b.Publisher != "Ace" || b.PageCount != 412 ||
		model.Names(b.Authors) != "Frank Herbert" || model.Names(b.Tags) != "sf" || b.ISBN10 != "0441172717" {
		t.Errorf("merged book %+v", b)
	}

	again := finished
	again.ISBN, again.Book.Title = "0441172717", "Ignored" // found by the ISBN-10 too
	for _, row := range []importLine{finished, again} {    // re-importing is harmless
		res = h.importOne(ctx, uid, row)
		check("re-import", res, profile.ImportExisting)
		if res.BookID != id || res.Title != "Diuna" {
			t.Errorf("re-import: %+v", res)
		}
	}
	if b := get(id); len(b.Events) != 2 || b.Title != "Diuna" {
		t.Errorf("after re-import: %d events, title %q", len(b.Events), b.Title)
	}

	res = h.importOne(ctx, uid, parse(3, map[string]string{"isbn": isbnOther, "to_read": "yes"}))
	check("source with another ISBN", res, profile.ImportAdded)
	if b := get(res.BookID); b.ISBN13 != isbnOther || b.ISBN10 != "0765326353" || len(b.ToRead) != 1 {
		t.Errorf("want the row's ISBNs and on to-read shelf, got %q %q, to-read %d", b.ISBN10, b.ISBN13, len(b.ToRead))
	}

	check("no author", h.importOne(ctx, uid, parse(4, map[string]string{"isbn": isbnNoAuthor})), profile.ImportIncomplete)
	check("no author, file has one", h.importOne(ctx, uid, parse(4, map[string]string{"isbn": isbnNoAuthor, "authors": "Someone"})), profile.ImportAdded)
	check("unknown ISBN", h.importOne(ctx, uid, parse(5, map[string]string{"isbn": isbnUnknown})), profile.ImportNotFound)
	res = h.importOne(ctx, uid, parse(5, map[string]string{"isbn": isbnUnknown, "title": "1984", "authors": "Orwell"}))
	check("unknown ISBN, details in file", res, profile.ImportAdded)
	if res.Msg == "" || res.Level() != profile.ImportWarn {
		t.Errorf("want a warning that the details came from the file: %+v", res)
	}

	// without an ISBN the file's details are used as they are, and found again
	noISBN := parse(6, map[string]string{"title": "Notes", "authors": "Ann, Bob", "start_date": "2021-06-01", "drop_date": "2021-07-01"})
	res = h.importOne(ctx, uid, noISBN)
	check("no ISBN", res, profile.ImportAdded)
	notes := res.BookID
	if b := get(notes); len(b.Events) != 2 || b.Events[0].Type == b.Events[1].Type {
		t.Errorf("no ISBN: events %+v", b.Events)
	}
	res = h.importOne(ctx, uid, noISBN)
	check("no ISBN again", res, profile.ImportExisting)
	if res.BookID != notes {
		t.Errorf("no ISBN again: %+v", res)
	}

	res = h.importOne(ctx, uid, parse(7, map[string]string{"isbn": "123"}))
	check("invalid", res, profile.ImportInvalid)
	if res.Msg == "" || res.ISBN != "123" || res.Level() != profile.ImportError {
		t.Errorf("invalid: %+v", res)
	}

	// a rating or review is only filled in where the user has none
	ownReview := func(id int64) *model.Review {
		own, _, err := h.db.GetReviews(ctx, id, uid)
		if err != nil {
			t.Fatal(err)
		}
		return own
	}
	if err := h.db.UpsertReview(ctx, &model.Review{Rating: 6, UserID: uid, BookID: notes}, false); err != nil {
		t.Fatal(err)
	}
	reviewed := noISBN
	reviewed.Rating, reviewed.Opinion = 9, "Good"
	check("review", h.importOne(ctx, uid, reviewed), profile.ImportExisting)
	if own := ownReview(notes); own.Rating != 6 || own.Opinion != "Good" {
		t.Errorf("after import: rating %d opinion %q, want 6 and Good", own.Rating, own.Opinion)
	}
	reviewed.Opinion = "Changed"
	h.importOne(ctx, uid, reviewed)
	if own := ownReview(notes); own.Opinion != "Good" {
		t.Errorf("opinion overwritten: %q", own.Opinion)
	}
	res = h.importOne(ctx, uid, parse(8, map[string]string{"isbn": isbnNoAuthor, "authors": "Someone", "rating": "3"}))
	if own := ownReview(res.BookID); own.Rating != 3 || own.Opinion != "" {
		t.Errorf("new review: %+v", own)
	}

	// an end date before the recorded start can't be added
	res = h.importOne(ctx, uid, importLine{Line: 8, ISBN: isbnDune, Drop: day("2022-01-01")})
	check("conflicting dates", res, profile.ImportFailed)
}

func TestImportJobs(t *testing.T) {
	var j importJobs
	a, b := uuid.New(), uuid.New()
	token := j.add(&importJob{userID: a, created: time.Now()})
	if j.take(token, b) != nil {
		t.Error("another user took the job")
	}
	if j.take(token, a) == nil {
		t.Error("owner couldn't take the job")
	}
	if j.take(token, a) != nil {
		t.Error("job taken twice")
	}
	old := j.add(&importJob{userID: a, created: time.Now().Add(-2 * importJobTimeout)})
	if j.take(old, a) != nil {
		t.Error("expired job taken")
	}
}

// fakeIdentifier finds books by ISBN only when given their title, and
// records the hint it got.
type fakeIdentifier struct {
	fakeFetcher
	got *[2]string
}

func (f fakeIdentifier) GetISBN(context.Context, string) (*model.Book, error) {
	return nil, httpjson.ErrNotFound
}

func (f fakeIdentifier) Identify(ctx context.Context, isbn, title, author string) (*model.Book, error) {
	*f.got = [2]string{title, author}
	if b, ok := f.books[isbn]; ok && b.Title == title {
		return &model.Book{Title: b.Title, SeriesName: "Kroniki Diuny"}, nil
	}
	return nil, httpjson.ErrNotFound
}

func TestLookupISBNIdentifier(t *testing.T) {
	ctx := context.Background()
	var got [2]string
	id := fakeIdentifier{fakeFetcher{books: map[string]*model.Book{isbnDune: {Title: "Diuna"}}}, &got}
	plain := fakeFetcher{books: map[string]*model.Book{isbnDune: {Title: "Diuna", Authors: model.PeopleFromNames("Frank Herbert")}}}

	b, err := lookupISBN(ctx, []Fetcher{id, plain}, nil, isbnDune)
	if err != nil || b.SeriesName != "Kroniki Diuny" || b.ISBN13 != isbnDune {
		t.Fatalf("b = %+v, err = %v", b, err)
	}
	if got != [2]string{"Diuna", "Frank Herbert"} {
		t.Errorf("hint = %q", got)
	}
	// No plain fetcher knows the ISBN: the identifier gives up, not hangs.
	got = [2]string{}
	if _, err := lookupISBN(ctx, []Fetcher{id, fakeFetcher{err: errors.New("boom")}}, nil, isbnDune); !errors.Is(err, httpjson.ErrNotFound) || got != [2]string{} {
		t.Errorf("err = %v, hint = %q", err, got)
	}
	// Only identifiers: nothing to wait for.
	if _, err := lookupISBN(ctx, []Fetcher{id}, nil, isbnDune); !errors.Is(err, httpjson.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestHintTrustOrder(t *testing.T) {
	id := fakeIdentifier{}
	fs := []Fetcher{fakeFetcher{}, id, fakeFetcher{}}
	ready := func(h *hint) bool {
		select {
		case <-h.ready:
			return true
		default:
			return false
		}
	}
	less := &model.Book{Title: "Wiedzmin Ostatnie zyczenie"}
	more := &model.Book{Title: "Ostatnie życzenie", Authors: model.PeopleFromNames("Andrzej Sapkowski")}

	h := newHint(fs)
	h.done(2, less)
	if ready(h) {
		t.Fatal("ready before the more trusted fetcher is done")
	}
	h.done(0, more)
	if title, author, ok := h.wait(context.Background()); !ok || title != more.Title || author != "Andrzej Sapkowski" {
		t.Errorf("hint = %q %q %v", title, author, ok)
	}

	h = newHint(fs)
	h.done(2, less)
	h.done(0, nil) // the trusted one has nothing: fall back to the next answer
	if title, _, ok := h.wait(context.Background()); !ok || title != less.Title {
		t.Errorf("fallback hint = %q %v", title, ok)
	}

	h = newHint(fs)
	h.done(0, more) // most trusted answered: no need to wait for the rest
	if !ready(h) {
		t.Error("not ready after the most trusted answer")
	}
}
