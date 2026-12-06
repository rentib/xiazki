package handler

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
	"xiazki/web/template/autofill"
)

// lookupTimeout bounds each source's answer to an ISBN lookup.
const lookupTimeout = 20 * time.Second

// coverTimeout bounds the cover finder's answer for one book.
const coverTimeout = 10 * time.Second

// lookupISBN asks every fetcher for the (normalized, valid) ISBN at once and
// merges their answers in trust order, as autofill does for one edition. When
// none has a cover, finder (if not nil) is asked for one. It returns
// httpjson.ErrNotFound when no fetcher knows the ISBN.
func lookupISBN(ctx context.Context, fetchers []Fetcher, finder CoverFinder, isbn string) (*model.Book, error) {
	v := autofill.AutofillFormValues{ISBN: isbn}
	answers := make([]*model.Book, len(fetchers))
	hint := newHint(fetchers)
	var wg sync.WaitGroup
	for i, f := range fetchers {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
			defer cancel()
			books, err := lookupFunc(f, i, v, hint)(ctx)
			if err != nil {
				logLookupErr(ctx, "isbn lookup failed", err, "source", f.Name(), "isbn", isbn)
				return
			}
			answers[i] = books[0]
		})
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var found []*model.Book
	for _, b := range answers {
		if b != nil {
			found = append(found, b)
		}
	}
	if len(found) == 0 {
		return nil, httpjson.ErrNotFound
	}
	b := mergeBooks(found)
	if b.CoverURL == "" {
		b.CoverURL = findCover(ctx, finder, b)
	}
	return b, nil
}

// findCover asks finder (if not nil) for the cover of b's edition, returning
// "" when there is none or b has no ISBN.
func findCover(ctx context.Context, finder CoverFinder, b *model.Book) string {
	isbn := editionKey(b)
	if finder == nil || isbn == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, coverTimeout)
	defer cancel()
	u, err := finder.CoverURL(ctx, isbn)
	if err != nil {
		if !errors.Is(err, httpjson.ErrNotFound) && ctx.Err() == nil {
			slog.Warn("cover lookup failed", "isbn", isbn, "error", err)
		}
		return ""
	}
	return u
}

// logLookupErr logs a source's failure; not finding the book and a
// cancelled request are not failures.
func logLookupErr(ctx context.Context, msg string, err error, attrs ...any) {
	if !errors.Is(err, httpjson.ErrNotFound) && ctx.Err() == nil {
		slog.Warn(msg, append(attrs, "error", err)...)
	}
}
