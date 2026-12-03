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

// lookupISBN asks every fetcher for the (normalized, valid) ISBN at once and
// merges their answers in trust order, as autofill does for one edition. It
// returns httpjson.ErrNotFound when no source knows the ISBN.
func lookupISBN(ctx context.Context, fetchers []Fetcher, isbn string) (*model.Book, error) {
	v := autofill.AutofillFormValues{ISBN: isbn}
	answers := make([]*model.Book, len(fetchers))
	var wg sync.WaitGroup
	for i, f := range fetchers {
		wg.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
			defer cancel()
			books, err := lookupFunc(f, v)(ctx)
			if err != nil {
				if !errors.Is(err, httpjson.ErrNotFound) && ctx.Err() == nil {
					slog.Warn("isbn lookup failed", "source", f.Name(), "isbn", isbn, "error", err)
				}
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
	return mergeBooks(found), nil
}
