package handler

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"xiazki/internal/database"
	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
	"xiazki/internal/utils"
	"xiazki/web/template/add_book"
	"xiazki/web/template/profile"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

const (
	maxImportRows    = 2000
	importWorkers    = 4 // rows looked up at once
	importJobTimeout = 10 * time.Minute
	dateLayout       = "2006-01-02"
)

// importLine is one CSV row. Zero dates are absent. A row with Err is
// invalid: it is reported, not imported.
type importLine struct {
	Line                int    // in the file, for messages
	RawISBN             string // as written
	ISBN                string // normalized; "" when the row has none
	Book                add_book.BookFormValues
	Start, Finish, Drop time.Time
	ToRead              bool
	Rating              int64  // 1-10; 0 when unrated
	Opinion             string // review text
	Err                 string
}

// parseImportCSV reads a reading-history CSV. The header row names the
// columns, in any order; unknown ones are ignored:
//   - isbn, and the add-book form's fields (title, authors, ...)
//   - start_date, finish_date, drop_date (YYYY-MM-DD) and to_read (true/false, yes/no, 1/0; blank is false)
//   - rating (whole number 1-10; blank is unrated) and review (text)
//
// Problems with single rows mark those rows invalid; errs is only for a
// file that can't be imported at all.
func parseImportCSV(r io.Reader) (rows []importLine, errs []string) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	cr.ReuseRecord = true

	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return nil, []string{"The file is empty"}
	}
	if err != nil {
		return nil, []string{csvError(err)}
	}
	col := map[string]int{}
	for i, name := range header {
		name = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(name, "\ufeff")))
		if _, dup := col[name]; !dup {
			col[name] = i
		}
	}
	_, hasISBN := col["isbn"]
	_, hasTitle := col["title"]
	if !hasISBN && !hasTitle {
		return nil, []string{`The header row needs an "isbn" or a "title" column`}
	}

	seen := map[string]int{} // book key -> line
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, []string{csvError(err)}
		}
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue // a row of empty fields
		}
		if len(rows) == maxImportRows {
			return nil, []string{fmt.Sprintf("Too many rows: at most %d books per import", maxImportRows)}
		}
		line, _ := cr.FieldPos(0)
		row := parseImportRow(line, func(name string) string {
			if i, ok := col[name]; ok && i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		})
		if row.Err == "" {
			key := row.key()
			if prev, dup := seen[key]; dup {
				row.Err = fmt.Sprintf("same book as line %d", prev)
			} else {
				seen[key] = line
			}
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, []string{"The file has no books"}
	}
	return rows, nil
}

// key identifies a row's book within the file: its ISBN-13, or without an
// ISBN its title and authors.
func (row importLine) key() string {
	if row.ISBN != "" {
		_, isbn13 := utils.ISBNPair(row.ISBN)
		return isbn13
	}
	authors := model.SplitNames(strings.ToLower(row.Book.Authors))
	slices.Sort(authors)
	return strings.ToLower(row.Book.Title) + "\x00" + strings.Join(authors, "\x00")
}

// parseImportRow reads one row's fields (get returns "" for absent ones).
func parseImportRow(line int, get func(column string) string) importLine {
	row := importLine{Line: line, RawISBN: get("isbn")}
	row.Book = add_book.BookFormValues{
		Title:        get("title"),
		Authors:      get("authors"),
		Translators:  get("translators"),
		Narrators:    get("narrators"),
		Tags:         get("tags"),
		Summary:      get("summary"),
		Language:     get("language"),
		PublishDate:  get("publish_date"),
		Publisher:    get("publisher"),
		PageCount:    get("page_count"),
		SeriesName:   get("series_name"),
		SeriesNumber: get("series_number"),
		CoverURL:     get("cover_url"),
	}
	invalid := func(format string, args ...any) importLine {
		row.Err = fmt.Sprintf(format, args...)
		return row
	}

	if row.RawISBN != "" {
		isbn, err := utils.StringToISBN(row.RawISBN)
		if err != nil {
			return invalid("invalid ISBN %q", row.RawISBN)
		}
		row.ISBN = isbn
	} else if row.Book.Title == "" || len(model.SplitNames(row.Book.Authors)) == 0 {
		// Without an ISBN the edition is unknown, so nothing is looked up.
		return invalid("without an ISBN, title and authors are needed")
	}
	errs := row.Book.Validate(context.Background()) // import messages are English for now
	delete(errs, "title") // both may come from the lookup
	delete(errs, "authors")
	if fields := slices.Sorted(maps.Keys(errs)); len(fields) > 0 {
		return invalid("%s: %s", fields[0], strings.ToLower(errs[fields[0]]))
	}

	for _, d := range []struct {
		column string
		dst    *time.Time
	}{{"start_date", &row.Start}, {"finish_date", &row.Finish}, {"drop_date", &row.Drop}} {
		if v := get(d.column); v != "" {
			t, err := time.Parse(dateLayout, v)
			if err != nil {
				return invalid("invalid %s %q, use YYYY-MM-DD", d.column, v)
			}
			*d.dst = t
		}
	}
	switch v := strings.ToLower(get("to_read")); v {
	case "", "false", "no", "0":
	case "true", "yes", "1":
		row.ToRead = true
	default:
		return invalid("to_read %q is not true, false, yes, no, 1 or 0", v)
	}
	if v := get("rating"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 1 || n > 10 {
			return invalid("rating %q is not a whole number from 1 to 10", v)
		}
		row.Rating = n
	}
	row.Opinion = get("review")

	end, endColumn := row.Finish, "finish_date"
	if !row.Drop.IsZero() {
		if !row.Finish.IsZero() {
			return invalid("a book can't be both finished and dropped")
		}
		end, endColumn = row.Drop, "drop_date"
	}
	if !row.Start.IsZero() && !end.IsZero() && end.Before(row.Start) {
		return invalid("%s is before start_date", endColumn)
	}
	if row.ToRead && !row.Start.IsZero() && end.IsZero() {
		return invalid("a book being read can't be on the to-read shelf")
	}
	return row
}

// joinMsg adds msg to a row's earlier messages.
func joinMsg(prev, msg string) string {
	if prev == "" {
		return msg
	}
	return prev + "; " + msg
}

func csvError(err error) string {
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		return fmt.Sprintf("Line %d: %v", pe.StartLine, pe.Err)
	}
	return "Couldn't read the file"
}

// importOne adds the row's book unless the library already has it, then
// records the user's dates and to-read shelf. A new book merges the row's
// details over what the sources know about its ISBN; a book already in the
// library is left as it is. Once lookups are done, writes complete even if
// ctx is cancelled.
func (h *Handler) importOne(ctx context.Context, userID uuid.UUID, row importLine) profile.ImportResult {
	res := profile.ImportResult{Line: row.Line, ISBN: cmp.Or(row.ISBN, row.RawISBN), Title: row.Book.Title}
	if row.Err != "" {
		res.Outcome, res.Msg = profile.ImportInvalid, row.Err
		return res
	}
	fail := func(err error) profile.ImportResult {
		if ctx.Err() == nil { // else the import was stopped and nobody sees this
			slog.Error("import row", "line", row.Line, "isbn", row.ISBN, "error", err)
		}
		res.Outcome, res.Msg = profile.ImportFailed, "something went wrong"
		return res
	}

	mine := row.Book.ToBook()
	mine.CoverURL = row.Book.CoverURL
	var id int64
	var err error
	if row.ISBN != "" {
		mine.ISBN10, mine.ISBN13 = utils.ISBNPair(row.ISBN)
		id, err = h.db.GetBookIDByISBN(ctx, mine.ISBN10, mine.ISBN13)
	} else {
		id, err = h.db.GetBookIDByTitleAuthors(ctx, mine.Title, model.SplitNames(row.Book.Authors))
	}
	switch {
	case err == nil:
		res.Outcome = profile.ImportExisting
	case !errors.Is(err, sql.ErrNoRows):
		return fail(err)
	default:
		b, found := mine, false
		if row.ISBN != "" {
			switch fetched, err := lookupISBN(ctx, h.fetcher, h.coverFinder, row.ISBN); {
			case err == nil:
				b, found = mergeBooks([]*model.Book{mine, fetched}), true
				// The row's ISBN is the user's edition; sources sometimes
				// answer with another one.
				b.ISBN10, b.ISBN13 = mine.ISBN10, mine.ISBN13
			case !errors.Is(err, httpjson.ErrNotFound):
				return fail(err)
			}
		}
		if b.Title == "" || len(b.Authors) == 0 {
			res.Outcome, res.Title = profile.ImportNotFound, b.Title
			if found {
				res.Outcome = profile.ImportIncomplete
			}
			return res
		}
		if row.ISBN != "" && !found {
			res.Msg = "not found online, details from the file"
		}
		if b.CoverURL != "" {
			if b.Cover, err = h.covers.Fetch(ctx, b.CoverURL); err != nil {
				slog.Warn("import cover", "line", row.Line, "url", b.CoverURL, "error", err)
				res.Msg = joinMsg(res.Msg, "cover couldn't be downloaded")
			}
			b.CoverURL = ""
		}
		ctx = context.WithoutCancel(ctx)
		switch err := h.db.InsertBook(ctx, b); {
		case errors.Is(err, database.ErrConflict):
			// added meanwhile by another user
			if id, err = h.db.GetBookIDByISBN(ctx, b.ISBN10, b.ISBN13); err != nil {
				return fail(err)
			}
			res.Outcome, res.Title, res.Msg = profile.ImportExisting, "", ""
		case err != nil:
			return fail(err)
		default:
			id, res.Outcome, res.Title = b.ID, profile.ImportAdded, b.Title
		}
	}
	res.BookID = id
	ctx = context.WithoutCancel(ctx)
	if res.Outcome == profile.ImportExisting {
		b, err := h.db.GetBook(ctx, id, uuid.Nil)
		if err != nil {
			return fail(err)
		}
		res.Title = b.Title
	}
	if err := h.shelve(ctx, userID, id, row); err != nil {
		if errors.Is(err, database.ErrEventConflict) {
			res.Outcome, res.Msg = profile.ImportFailed, "dates conflict with ones you already have"
			return res
		}
		return fail(err)
	}
	return res
}

// shelve records the row's dates, to-read shelf, rating and review for the
// user: a start date alone means reading, a finish or drop date ends the
// reading. A rating or review the user already has is kept.
func (h *Handler) shelve(ctx context.Context, userID uuid.UUID, bookID int64, row importLine) error {
	event := func(t model.EventType, date time.Time) error {
		if date.IsZero() {
			return nil
		}
		return h.db.InsertEvent(ctx, &model.Event{Type: t, Date: date, UserID: userID, BookID: bookID})
	}
	if err := event(model.EventReading, row.Start); err != nil {
		return err
	}
	if err := event(model.EventFinished, row.Finish); err != nil {
		return err
	}
	if err := event(model.EventDropped, row.Drop); err != nil {
		return err
	}
	if row.ToRead { // after the start date, which takes the book off the shelf
		if err := h.db.SetToRead(ctx, userID, bookID, true); err != nil {
			return err
		}
	}
	if row.Rating != 0 || row.Opinion != "" {
		return h.db.FillReview(ctx, &model.Review{Rating: row.Rating, Opinion: row.Opinion, UserID: userID, BookID: bookID})
	}
	return nil
}

// importJob is an accepted upload waiting for its results stream.
type importJob struct {
	userID  uuid.UUID
	rows    []importLine
	created time.Time
}

// importJobs holds accepted uploads until their stream starts. Each can be
// streamed once, by its owner, within importJobTimeout.
type importJobs struct {
	mu   sync.Mutex
	jobs map[string]*importJob
}

func (j *importJobs) add(job *importJob) string {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.jobs == nil {
		j.jobs = map[string]*importJob{}
	}
	for token, old := range j.jobs {
		if time.Since(old.created) > importJobTimeout {
			delete(j.jobs, token)
		}
	}
	token := rand.Text()
	j.jobs[token] = job
	return token
}

// take removes and returns the user's job, or nil.
func (j *importJobs) take(token string, userID uuid.UUID) *importJob {
	j.mu.Lock()
	defer j.mu.Unlock()
	job := j.jobs[token]
	if job == nil || job.userID != userID || time.Since(job.created) > importJobTimeout {
		return nil
	}
	delete(j.jobs, token)
	return job
}

// GetProfileImport answers with an empty upload card, to import another file.
func (h *Handler) GetProfileImport(c *echo.Context) error {
	return Render(c, profile.ImportCard(nil))
}

// PostProfileImport validates an uploaded CSV and, if it's fine, answers
// with the results panel that streams the import.
func (h *Handler) PostProfileImport(c *echo.Context) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return Render(c, profile.ImportCard([]string{"Choose a CSV file"}))
	}
	f, err := fh.Open()
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	rows, errs := parseImportCSV(f)
	if len(errs) > 0 {
		return Render(c, profile.ImportCard(errs))
	}
	token := h.imports.add(&importJob{userID: currentUser(c).ID, rows: rows, created: time.Now()})
	return Render(c, profile.ImportResults(token, len(rows)))
}

// GetProfileImportSSE imports an accepted upload, importWorkers rows at a
// time, streaming a "row" event per result and a final "close" summary.
// Closing the stream stops the rows not yet started.
func (h *Handler) GetProfileImportSSE(c *echo.Context) error {
	user := currentUser(c)
	job := h.imports.take(c.Param("token"), user.ID)
	if job == nil {
		return echo.NewHTTPError(http.StatusNotFound, "Import expired, upload the file again")
	}
	ctx, cancel := context.WithCancel(c.Request().Context())
	defer cancel()
	w, err := startSSE(c)
	if err != nil {
		return err
	}

	todo := make(chan importLine)
	results := make(chan profile.ImportResult)
	go func() {
		defer close(todo)
		for _, row := range job.rows {
			select {
			case todo <- row:
			case <-ctx.Done():
				return
			}
		}
	}()
	var wg sync.WaitGroup
	for range importWorkers {
		wg.Go(func() {
			for row := range todo {
				res := h.importOne(ctx, user.ID, row)
				select {
				case results <- res:
				case <-ctx.Done():
					return
				}
			}
		})
	}
	go func() { wg.Wait(); close(results) }()

	counts := map[profile.ImportLevel]int{}
	done := 0
	for res := range results {
		counts[res.Level()]++
		done++
		if err := sseEvent(ctx, w, "row", profile.ImportRow(res, done, len(job.rows))); err != nil {
			return nil // client went away; deferred cancel stops the workers
		}
	}
	_ = sseEvent(ctx, w, "close", profile.ImportDone(counts))
	return nil
}
