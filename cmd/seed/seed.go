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

	var fetched []*model.Book
	for _, isbn := range isbns {
		if b := s.fetch(ctx, isbn); b != nil {
			fetched = append(fetched, b)
		} else {
			sum.Skipped++
		}
	}
	if len(fetched) == 0 {
		return nil, sum, errors.New("no books could be fetched")
	}

	u := &model.User{Username: devUser}
	if err := u.SetPassword(devPassword); err != nil {
		return nil, sum, err
	}
	if err := s.DB.CreateUser(ctx, u); err != nil {
		return nil, sum, err
	}

	var added []*model.Book
	for _, b := range fetched {
		if b.CoverURL != "" {
			name, err := s.FetchCover(ctx, b.CoverURL)
			if err != nil {
				s.Logf("%s: cover: %v", b.Title, err)
			}
			b.Cover, b.CoverURL = name, ""
		}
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
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for _, f := range s.Fetchers {
		b, err := f.GetISBN(ctx, isbn)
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

func (s *Seeder) activity(context.Context, *model.User, []*model.Book) error { return nil }
