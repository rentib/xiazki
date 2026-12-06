package handler

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
	"xiazki/internal/utils"
	"xiazki/web/template/autofill"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"
)

// searchLimit caps the matches each source returns for a title/author search.
const searchLimit = 8

// parseAutofill reads an autofill request: a valid ISBN looks that edition
// up, otherwise a title and/or author searches. ok is false when there is
// nothing to look up; errs explains why once the form has been submitted.
func parseAutofill(q url.Values) (v autofill.AutofillFormValues, errs map[string]string, ok bool) {
	v = autofill.AutofillFormValues{
		ISBN:   strings.TrimSpace(q.Get("isbn")),
		Title:  strings.TrimSpace(q.Get("title")),
		Author: strings.TrimSpace(q.Get("author")),
	}
	_, submitted := q["isbn"]
	switch {
	case v.ISBN != "":
		isbn, err := utils.StringToISBN(v.ISBN)
		if err != nil {
			return v, map[string]string{"isbn": "Invalid ISBN format"}, false
		}
		v.ISBN = isbn
		return v, nil, true
	case v.Title != "" || v.Author != "":
		return v, nil, true
	case submitted:
		return v, map[string]string{"isbn": "Enter an ISBN, or a title and/or author"}, false
	}
	return v, nil, false
}

func (h *Handler) GetAddBookAutofill(c *echo.Context) error {
	v, errs, ok := parseAutofill(c.QueryParams())
	if !ok {
		return Render(c, autofill.AutofillModal(autofill.Data{Values: v, Errors: errs}))
	}
	return Render(c, autofill.MatchListModal(autofill.Data{Values: v}))
}

type match struct {
	source int // index into h.fetcher
	book   *model.Book
}

// edition is one match card: the answers for one edition, most trusted first.
type edition struct {
	id      string
	answers []match
	cover   string // from the cover finder, used when no answer has one
}

// GetAddBookAutofillSSE queries all fetchers concurrently (by ISBN, or the
// Searchers by title/author) and streams each match as a "match" event.
// Answers for the same edition (ISBN-13) merge into one card: the first one
// appends it, later ones re-send it merged with hx-swap-oob to replace it in
// place. Once all fetchers are done, cards still without a cover ask the
// cover finder and are re-sent if it has one. A final "close" event replaces
// the spinner.
func (h *Handler) GetAddBookAutofillSSE(c *echo.Context) error {
	v, _, ok := parseAutofill(c.QueryParams())
	if !ok {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid ISBN or empty search")
	}
	ctx, cancel := context.WithTimeout(c.Request().Context(), 20*time.Second)
	defer cancel()

	w, err := startSSE(c)
	if err != nil {
		return err
	}

	matches := make(chan match)
	hint := newHint(h.fetcher)
	var wg sync.WaitGroup
	for i, f := range h.fetcher {
		lookup := lookupFunc(f, i, v, hint)
		if lookup == nil {
			continue
		}
		wg.Go(func() {
			books, err := lookup(ctx)
			if err != nil {
				logLookupErr(ctx, "autofill lookup failed", err, "source", f.Name())
				return
			}
			for _, b := range books {
				select {
				case matches <- match{i, b}:
				case <-ctx.Done():
					return
				}
			}
		})
	}
	go func() { wg.Wait(); close(matches) }()

	editions := map[string]*edition{}
	n := 0
	for m := range matches {
		key := editionKey(m.book)
		e, seen := editions[key]
		if !seen {
			n++
			e = &edition{id: "match-" + strconv.Itoa(n)}
			if key != "" {
				editions[key] = e
			}
		}
		i, _ := slices.BinarySearchFunc(e.answers, m.source, func(a match, s int) int { return cmp.Compare(a.source, s) })
		e.answers = slices.Insert(e.answers, i, m)
		if err := sseEvent(ctx, w, "match", h.matchItem(e, seen)); err != nil {
			return nil // client went away; deferred cancel stops the fetchers
		}
	}
	for e := range h.findCovers(ctx, editions) {
		if err := sseEvent(ctx, w, "match", h.matchItem(e, true)); err != nil {
			return nil
		}
	}
	_ = sseEvent(ctx, w, "close", autofill.Done(n))
	return nil
}

// findCovers asks the cover finder, concurrently, for the editions whose
// merged answer has no cover, and yields those it found one for.
func (h *Handler) findCovers(ctx context.Context, editions map[string]*edition) <-chan *edition {
	found := make(chan *edition)
	var wg sync.WaitGroup
	for _, e := range editions {
		b := e.merged()
		if b.CoverURL != "" {
			continue
		}
		wg.Go(func() {
			if e.cover = findCover(ctx, h.coverFinder, b); e.cover != "" {
				select {
				case found <- e:
				case <-ctx.Done():
				}
			}
		})
	}
	go func() { wg.Wait(); close(found) }()
	return found
}

// merged combines the edition's answers, most trusted first.
func (e *edition) merged() *model.Book {
	books := make([]*model.Book, len(e.answers))
	for i, a := range e.answers {
		books[i] = a.book
	}
	b := mergeBooks(books)
	b.CoverURL = cmp.Or(b.CoverURL, e.cover)
	return b
}

// matchItem renders an edition's merged card; oob replaces the sent one.
func (h *Handler) matchItem(e *edition, oob bool) templ.Component {
	var sources []string
	for _, a := range e.answers {
		if name := h.fetcher[a.source].Name(); !slices.Contains(sources, name) {
			sources = append(sources, name)
		}
	}
	return autofill.MatchItem(e.merged(), sources, e.id, oob)
}

// lookupFunc returns how f answers the request, or nil when it can't (a
// search on a source without one). For an ISBN, the answer (or failure) of
// plain fetcher i goes to hint, which an Identifier waits on.
func lookupFunc(f Fetcher, i int, v autofill.AutofillFormValues, hint *hint) func(context.Context) ([]*model.Book, error) {
	if v.ISBN != "" {
		isbn10, isbn13 := utils.ISBNPair(v.ISBN)
		id, isIdentifier := f.(Identifier)
		return func(ctx context.Context) ([]*model.Book, error) {
			var b *model.Book
			var err error
			if isIdentifier {
				title, author, ok := hint.wait(ctx)
				if !ok {
					return nil, httpjson.ErrNotFound
				}
				b, err = id.Identify(ctx, v.ISBN, title, author)
			} else {
				b, err = f.GetISBN(ctx, v.ISBN)
				hint.done(i, b)
			}
			if err != nil {
				return nil, err
			}
			b.ISBN10 = cmp.Or(b.ISBN10, isbn10)
			b.ISBN13 = cmp.Or(b.ISBN13, isbn13)
			return []*model.Book{b}, nil
		}
	}
	s, ok := f.(Searcher)
	if !ok {
		return nil
	}
	return func(ctx context.Context) ([]*model.Book, error) {
		return s.Search(ctx, v.Title, v.Author, searchLimit)
	}
}

// hint hands Identifiers the title and first author of the most trusted
// answer to an ISBN lookup: it is ready once some fetcher has answered and
// every more trusted one is done, or with nothing once all are done.
type hint struct {
	mu            sync.Mutex
	state         []*model.Book // per fetcher: pending (nil), none or an answer
	title, author string
	ready         chan struct{}
	closed        bool
}

// none marks a fetcher that is done without an answer (or an Identifier,
// which gives none).
var none = &model.Book{}

func newHint(fetchers []Fetcher) *hint {
	h := &hint{state: make([]*model.Book, len(fetchers)), ready: make(chan struct{})}
	for i, f := range fetchers {
		if _, ok := f.(Identifier); ok {
			h.state[i] = none
		}
	}
	h.mu.Lock()
	h.check()
	h.mu.Unlock()
	return h
}

// done records fetcher i's answer, nil when it had none.
func (h *hint) done(i int, b *model.Book) {
	if b == nil || b.Title == "" {
		b = none
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.state[i] = b
	h.check()
}

func (h *hint) check() {
	if h.closed {
		return
	}
	for _, b := range h.state {
		switch {
		case b == nil:
			return // a more trusted fetcher may still answer
		case b != none:
			h.title = b.Title
			if len(b.Authors) > 0 {
				h.author = b.Authors[0].Name
			}
		default:
			continue
		}
		break
	}
	h.closed = true
	close(h.ready)
}

// wait returns the hint, ok false when no fetcher found the book.
func (h *hint) wait(ctx context.Context) (title, author string, ok bool) {
	select {
	case <-h.ready:
	case <-ctx.Done():
		return "", "", false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.title, h.author, h.title != ""
}

// startSSE sends the headers of an event stream.
func startSSE(c *echo.Context) (http.ResponseWriter, error) {
	w := c.Response()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	return w, http.NewResponseController(w).Flush()
}

// sseEvent writes a rendered component as one SSE event; every line of the
// HTML needs its own "data:" prefix.
func sseEvent(ctx context.Context, w http.ResponseWriter, event string, comp templ.Component) error {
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
	return http.NewResponseController(w).Flush()
}
