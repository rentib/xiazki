package main

import (
	"cmp"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"xiazki/internal/database"
	"xiazki/internal/handler"
	"xiazki/internal/model"
	"xiazki/internal/utils"
)

const devUser, devPassword = "dev", "dev"

var ErrNotEmpty = errors.New("database already has users or books")

// Seeder fills an empty database with a dev admin, books fetched by ISBN
// and some reading activity. Network access is injected for tests.
type Seeder struct {
	DB         *database.DB
	Fetchers   []handler.Fetcher                                     // tried in order; first match wins
	FetchCover func(ctx context.Context, url string) (string, error) // returns the stored file name
	Rand       *rand.Rand
	Now        time.Time
	Logf       func(format string, args ...any)

	FetchTimeout time.Duration // per fetcher call; 0 means 20s
}

type Summary struct{ Added, Skipped int }

//go:embed isbns.txt
var isbnList string

// ParseISBNs reads one ISBN per line; "#" starts a comment and blank lines
// are ignored. ISBNs are returned normalized, in file order.
func ParseISBNs(text string) ([]string, error) {
	var isbns []string
	for i, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		isbn, err := utils.StringToISBN(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		isbns = append(isbns, isbn)
	}
	return isbns, nil
}

// Run seeds the database. All books are fetched before anything is written,
// so a run that fetches nothing leaves the database untouched.
func (s *Seeder) Run(ctx context.Context, isbns []string) (*model.User, Summary, error) {
	var sum Summary
	if err := s.checkEmpty(ctx); err != nil {
		return nil, sum, err
	}

	// All network work (metadata and covers) happens before the first write.
	var fetched []*model.Book
	for _, isbn := range isbns {
		b := s.fetch(ctx, isbn)
		if b == nil {
			sum.Skipped++
			continue
		}
		if b.CoverURL != "" {
			name, err := s.FetchCover(ctx, b.CoverURL)
			if err != nil {
				s.Logf("%s: cover: %v", b.Title, err)
			}
			b.Cover, b.CoverURL = name, ""
		}
		fetched = append(fetched, b)
	}
	if len(fetched) == 0 {
		return nil, sum, errors.New("no books could be fetched")
	}

	// Writes ignore the deadline: stopping halfway would leave a database
	// that the next run refuses.
	ctx = context.WithoutCancel(ctx)

	u := &model.User{Username: devUser}
	if err := u.SetPassword(devPassword); err != nil {
		return nil, sum, err
	}
	if err := s.DB.CreateUser(ctx, u); err != nil {
		return nil, sum, err
	}

	var added []*model.Book
	for _, b := range fetched {
		switch err := s.DB.InsertBook(ctx, b); {
		case errors.Is(err, database.ErrConflict):
			s.Logf("%s: already added under another ISBN, skipping", b.Title)
			sum.Skipped++
		case err != nil:
			return nil, sum, fmt.Errorf("%s: %w", b.Title, err)
		default:
			added = append(added, b)
			sum.Added++
		}
	}
	return u, sum, s.activity(ctx, u, added)
}

func (s *Seeder) checkEmpty(ctx context.Context) error {
	hasUsers, err := s.DB.HasUsers(ctx)
	if err != nil {
		return err
	}
	hasBooks, err := s.DB.NewSelect().Model((*model.Book)(nil)).Exists(ctx)
	if err != nil {
		return err
	}
	if hasUsers || hasBooks {
		return ErrNotEmpty
	}
	return nil
}

// fetch returns the first fetcher's match for isbn, or nil (logged).
func (s *Seeder) fetch(ctx context.Context, isbn string) *model.Book {
	for _, f := range s.Fetchers {
		b, err := s.fetchOne(ctx, f, isbn)
		if err != nil {
			s.Logf("%s %s: %v", f.Name(), isbn, err)
			continue
		}
		isbn10, isbn13 := utils.ISBNPair(isbn)
		b.ISBN10 = cmp.Or(b.ISBN10, isbn10)
		b.ISBN13 = cmp.Or(b.ISBN13, isbn13)
		return b
	}
	return nil
}

// fetchOne gives each fetcher its own timeout, so a slow one can't use up
// the next one's time.
func (s *Seeder) fetchOne(ctx context.Context, f handler.Fetcher, isbn string) (*model.Book, error) {
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(s.FetchTimeout, 20*time.Second))
	defer cancel()
	return f.GetISBN(ctx, isbn)
}

var opinions = []string{
	"Slow to start, but it stayed with me for weeks.",
	"Every page earns its place.",
	"I'll be rereading this one.",
	"Not what I expected, in the best way.",
}

const day = 24 * time.Hour

// activity gives u a random but deterministic shelf: per book nothing,
// to-read, reading, finished (rated, sometimes reviewed) or dropped.
func (s *Seeder) activity(ctx context.Context, u *model.User, books []*model.Book) error {
	finished := 0
	for _, b := range books {
		p := s.Rand.IntN(100)
		if p < 20 {
			continue
		}
		if p < 40 {
			if err := s.DB.SetToRead(ctx, u.ID, b.ID, true); err != nil {
				return err
			}
			continue
		}
		start := s.Now.Add(-time.Duration(30+s.Rand.IntN(1095-30+1)) * day)
		if err := s.event(ctx, u, b, model.EventReading, start); err != nil {
			return err
		}
		if p < 55 {
			continue
		}
		end := start.Add(time.Duration(3+s.Rand.IntN(60-3+1)) * day)
		if end.After(s.Now) {
			end = s.Now
		}
		if p >= 90 {
			if err := s.event(ctx, u, b, model.EventDropped, end); err != nil {
				return err
			}
			continue
		}
		if err := s.event(ctx, u, b, model.EventFinished, end); err != nil {
			return err
		}
		r := &model.Review{UserID: u.ID, BookID: b.ID, Rating: 5 + s.Rand.Int64N(6)}
		withOpinion := finished%3 == 0
		if withOpinion {
			r.Opinion = opinions[s.Rand.IntN(len(opinions))]
		}
		if err := s.DB.UpsertReview(ctx, r, withOpinion); err != nil {
			return err
		}
		finished++
	}
	return nil
}

func (s *Seeder) event(ctx context.Context, u *model.User, b *model.Book, t model.EventType, date time.Time) error {
	return s.DB.InsertEvent(ctx, &model.Event{Type: t, Date: date, UserID: u.ID, BookID: b.ID})
}
