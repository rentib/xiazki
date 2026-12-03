package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"xiazki/internal/database"
	"xiazki/internal/handler"
	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
)

func TestParseISBNs(t *testing.T) {
	got, err := ParseISBNs("# classics\n978-0-14-044926-6\n\n  9780060652951  # Lewis\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"9780140449266", "9780060652951"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseISBNsInvalid(t *testing.T) {
	_, err := ParseISBNs("9780140449266\nnot-an-isbn\n")
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("want error naming line 2, got %v", err)
	}
}

func TestEmbeddedList(t *testing.T) {
	got, err := ParseISBNs(isbnList)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 25 {
		t.Fatalf("got %d ISBNs, want 25", len(got))
	}
	seen := map[string]bool{}
	for _, isbn := range got {
		if seen[isbn] {
			t.Fatalf("duplicate %s", isbn)
		}
		seen[isbn] = true
	}
}

type fakeFetcher struct {
	books map[string]*model.Book // by ISBN
	err   error                  // returned for ISBNs not in books
}

func (f fakeFetcher) Name() string { return "fake" }

func (f fakeFetcher) GetISBN(ctx context.Context, isbn string) (*model.Book, error) {
	if err := ctx.Err(); err != nil { // like a real HTTP fetcher
		return nil, err
	}
	if b, ok := f.books[isbn]; ok {
		c := *b
		return &c, nil
	}
	return nil, cmp.Or(f.err, httpjson.ErrNotFound)
}

const isbnA, isbnB = "9780140449266", "9780060652951"

func book(title, isbn13, cover string) *model.Book {
	return &model.Book{Title: title, ISBN13: isbn13, CoverURL: cover, Authors: model.PeopleFromNames("Someone")}
}

func newSeeder(t *testing.T, fetchers ...handler.Fetcher) *Seeder {
	t.Helper()
	db, err := database.InitDB(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return &Seeder{
		DB:         db,
		Fetchers:   fetchers,
		FetchCover: func(context.Context, string) (string, error) { return "", errors.New("no covers in tests") },
		Rand:       rand.New(rand.NewPCG(1, 2)),
		Now:        time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
		Logf:       t.Logf,
	}
}

func books(t *testing.T, s *Seeder, u *model.User) []*model.Book {
	t.Helper()
	bs, err := s.DB.ListBooks(context.Background(), u.ID, nil)
	if err != nil {
		t.Fatal(err)
	}
	return bs
}

func TestRunSeeds(t *testing.T) {
	s := newSeeder(t, fakeFetcher{books: map[string]*model.Book{isbnA: book("A", isbnA, ""), isbnB: book("B", isbnB, "")}})
	u, sum, err := s.Run(context.Background(), []string{isbnA, isbnB})
	if err != nil {
		t.Fatal(err)
	}
	if sum != (Summary{Added: 2}) {
		t.Fatalf("summary %+v", sum)
	}
	if u.Username != "dev" || !u.IsAdmin() || !u.CheckPassword("dev") {
		t.Fatalf("bad dev user %+v", u)
	}
	if got := books(t, s, u); len(got) != 2 {
		t.Fatalf("got %d books", len(got))
	}
}

func TestRunFallsBackToNextFetcher(t *testing.T) {
	s := newSeeder(t,
		fakeFetcher{err: errors.New("boom")},
		fakeFetcher{books: map[string]*model.Book{isbnA: book("From B", isbnA, "")}},
	)
	u, sum, err := s.Run(context.Background(), []string{isbnA})
	if err != nil || sum.Added != 1 {
		t.Fatalf("sum %+v err %v", sum, err)
	}
	if got := books(t, s, u); got[0].Title != "From B" {
		t.Fatalf("title %q", got[0].Title)
	}
}

func TestRunCoverFailureKeepsBook(t *testing.T) {
	s := newSeeder(t, fakeFetcher{books: map[string]*model.Book{isbnA: book("A", isbnA, "https://example.com/a.jpg")}})
	u, sum, err := s.Run(context.Background(), []string{isbnA})
	if err != nil || sum.Added != 1 {
		t.Fatalf("sum %+v err %v", sum, err)
	}
	if got := books(t, s, u); got[0].Cover != "" {
		t.Fatalf("cover %q", got[0].Cover)
	}
}

func TestRunCoverStored(t *testing.T) {
	s := newSeeder(t, fakeFetcher{books: map[string]*model.Book{isbnA: book("A", isbnA, "https://example.com/a.jpg")}})
	var asked string
	s.FetchCover = func(_ context.Context, url string) (string, error) { asked = url; return "abc.jpg", nil }
	u, _, err := s.Run(context.Background(), []string{isbnA})
	if err != nil {
		t.Fatal(err)
	}
	if got := books(t, s, u); got[0].Cover != "abc.jpg" || asked != "https://example.com/a.jpg" {
		t.Fatalf("cover %q, asked %q", got[0].Cover, asked)
	}
}

func TestRunConflictSkipped(t *testing.T) {
	// two ISBNs resolving to the same edition
	s := newSeeder(t, fakeFetcher{books: map[string]*model.Book{isbnA: book("A", isbnA, ""), isbnB: book("A again", isbnA, "")}})
	_, sum, err := s.Run(context.Background(), []string{isbnA, isbnB})
	if err != nil || sum != (Summary{Added: 1, Skipped: 1}) {
		t.Fatalf("sum %+v err %v", sum, err)
	}
}

func TestRunNothingFetched(t *testing.T) {
	s := newSeeder(t, fakeFetcher{})
	if _, _, err := s.Run(context.Background(), []string{isbnA}); err == nil {
		t.Fatal("expected error")
	}
	if has, _ := s.DB.HasUsers(context.Background()); has {
		t.Fatal("dev user created despite no books")
	}
}

func TestRunRefusesNonEmpty(t *testing.T) {
	s := newSeeder(t, fakeFetcher{books: map[string]*model.Book{isbnA: book("A", isbnA, "")}})
	if _, _, err := s.Run(context.Background(), []string{isbnA}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Run(context.Background(), []string{isbnA}); !errors.Is(err, ErrNotEmpty) {
		t.Fatalf("want ErrNotEmpty, got %v", err)
	}
}

type outcome struct {
	status string // "", "to-read", or the latest event type
	rating int64
}

// seedActivity runs activity for a fresh dev user over 20 books and returns
// each book's outcome by title, plus the loaded books.
func seedActivity(t *testing.T) (map[string]outcome, []*model.Book, *Seeder) {
	t.Helper()
	ctx := context.Background()
	s := newSeeder(t)
	u := &model.User{Username: devUser}
	must(t, u.SetPassword(devPassword))
	must(t, s.DB.CreateUser(ctx, u))
	var bs []*model.Book
	for i := range 20 {
		b := &model.Book{Title: fmt.Sprintf("Book %02d", i), Authors: model.PeopleFromNames("Someone")}
		must(t, s.DB.InsertBook(ctx, b))
		bs = append(bs, b)
	}
	must(t, s.activity(ctx, u, bs))

	out := map[string]outcome{}
	loaded := books(t, s, u)
	for _, b := range loaded {
		var o outcome
		if len(b.ToRead) > 0 {
			o.status = "to-read"
		}
		for _, e := range b.Events {
			if o.status == "" || e.Type != model.EventReading {
				o.status = string(e.Type)
			}
		}
		own, _, err := s.DB.GetReviews(ctx, b.ID, u.ID)
		must(t, err)
		o.rating = own.Rating
		out[b.Title] = o
	}
	return out, loaded, s
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestActivityDeterministic(t *testing.T) {
	a, _, _ := seedActivity(t)
	b, _, _ := seedActivity(t)
	if !maps.Equal(a, b) {
		t.Fatalf("runs differ:\n%v\n%v", a, b)
	}
}

func TestActivityValid(t *testing.T) {
	out, loaded, s := seedActivity(t)
	seen := map[string]bool{}
	for _, o := range out {
		seen[o.status] = true
		if o.status == string(model.EventFinished) && (o.rating < 5 || o.rating > 10) {
			t.Errorf("finished book rated %d", o.rating)
		}
	}
	for _, st := range []string{"", "to-read", "reading", "finished", "dropped"} {
		if !seen[st] {
			t.Errorf("no book with status %q: %v", st, out)
		}
	}
	for _, b := range loaded {
		var start time.Time
		for _, e := range b.Events {
			if e.Date.After(s.Now) {
				t.Errorf("%s: event in the future: %v", b.Title, e.Date)
			}
			if e.Type == model.EventReading {
				start = e.Date
			}
		}
		for _, e := range b.Events {
			if e.Type != model.EventReading && (start.IsZero() || e.Date.Before(start)) {
				t.Errorf("%s: %s without an earlier reading event", b.Title, e.Type)
			}
		}
	}
}

func TestCheckEnv(t *testing.T) {
	for env, wantErr := range map[string]bool{"prod": true, "": false, "dev": false} {
		err := checkEnv(func(string) string { return env })
		if (err != nil) != wantErr {
			t.Errorf("XIAZKI_MODE=%q: err %v", env, err)
		}
	}
}

type slowFetcher struct{}

func (slowFetcher) Name() string { return "slow" }

func (slowFetcher) GetISBN(ctx context.Context, _ string) (*model.Book, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRunSlowFetcherDoesNotStarveNext(t *testing.T) {
	s := newSeeder(t, slowFetcher{}, fakeFetcher{books: map[string]*model.Book{isbnA: book("A", isbnA, "")}})
	s.FetchTimeout = 50 * time.Millisecond
	_, sum, err := s.Run(context.Background(), []string{isbnA})
	if err != nil || sum.Added != 1 {
		t.Fatalf("sum %+v err %v", sum, err)
	}
}

func TestRunWritesSurviveDeadline(t *testing.T) {
	// The deadline expiring during network work must not leave a half-seeded DB.
	s := newSeeder(t, fakeFetcher{books: map[string]*model.Book{isbnA: book("A", isbnA, "https://example.com/a.jpg"), isbnB: book("B", isbnB, "")}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.FetchCover = func(context.Context, string) (string, error) { cancel(); return "", context.Canceled }
	// A is fetched and must be written; B comes after the deadline and is skipped.
	_, sum, err := s.Run(ctx, []string{isbnA, isbnB})
	if err != nil || sum != (Summary{Added: 1, Skipped: 1}) {
		t.Fatalf("sum %+v err %v", sum, err)
	}
}
