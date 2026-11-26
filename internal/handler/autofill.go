package handler

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
	"xiazki/internal/utils"
	"xiazki/web/template/add_book"
	"xiazki/web/template/autofill"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v4"
)

func (h *Handler) GetAddBookAutofill(c echo.Context) error {
	// TODO: autofill from title/author

	// TODO: better error handling
	isbn, err := utils.StringToISBN(c.QueryParam("isbn"))
	afv := autofill.AutofillFormValues{
		ISBN: isbn,
	}

	if err != nil {
		errors := map[string]string{}
		if isbn != "" {
			errors = map[string]string{"isbn": "Invalid ISBN format"}
		}
		return Render(c, autofill.AutofillModal(autofill.Data{
			Values: afv,
			Errors: errors,
		}))
	}

	return Render(c, autofill.MatchListModal(autofill.Data{Values: afv}))
}

// GetAddBookAutofillSSE queries all fetchers concurrently and streams each
// match as an SSE "message"; a final "close" event replaces the spinner.
func (h *Handler) GetAddBookAutofillSSE(c echo.Context) error {
	isbn, err := utils.StringToISBN(c.QueryParam("isbn"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid ISBN")
	}
	ctx, cancel := context.WithTimeout(c.Request().Context(), 20*time.Second)
	defer cancel()

	w := c.Response()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	w.Flush()

	isbn10, isbn13 := utils.ISBNPair(isbn)
	matches := make(chan *model.Book)
	var wg sync.WaitGroup
	for _, f := range h.fetcher {
		wg.Go(func() {
			b, err := f.GetISBN(ctx, isbn)
			if err != nil {
				if !errors.Is(err, httpjson.ErrNotFound) && ctx.Err() == nil {
					log.Printf("autofill %s: %v", f.Name(), err)
				}
				return
			}
			b.ISBN10 = cmp.Or(b.ISBN10, isbn10)
			b.ISBN13 = cmp.Or(b.ISBN13, isbn13)
			select {
			case matches <- b:
			case <-ctx.Done():
			}
		})
	}
	go func() { wg.Wait(); close(matches) }()

	n := 0
	for b := range matches {
		if err := sseEvent(ctx, w, "message", autofill.MatchItem(b)); err != nil {
			return nil // client went away; deferred cancel stops the fetchers
		}
		n++
	}
	_ = sseEvent(ctx, w, "close", autofill.Done(n))
	return nil
}

// sseEvent writes a rendered component as one SSE event; every line of the
// HTML needs its own "data:" prefix.
func sseEvent(ctx context.Context, w *echo.Response, event string, comp templ.Component) error {
	var buf bytes.Buffer
	if err := comp.Render(ctx, &buf); err != nil {
		return err
	}
	var out strings.Builder
	out.WriteString("event: " + event + "\n")
	for line := range strings.Lines(buf.String()) {
		out.WriteString("data: " + strings.TrimRight(line, "\r\n") + "\n")
	}
	out.WriteString("\n")
	if _, err := io.WriteString(w, out.String()); err != nil {
		return err
	}
	w.Flush()
	return nil
}

func (h *Handler) PostAddBookAutofillSelect(c echo.Context) error {
	var bfv add_book.BookFormValues
	if err := c.Bind(&bfv); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid form data")
	}

	return Render(c, add_book.Show(add_book.Data{
		Op:     add_book.Add,
		Values: bfv,
	}))
}
