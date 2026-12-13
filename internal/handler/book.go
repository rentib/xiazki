package handler

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"

	"xiazki/internal/covers"
	"xiazki/internal/database"
	"xiazki/internal/i18n"
	"xiazki/internal/model"
	"xiazki/web/template/add_book"
	"xiazki/web/template/author"
	"xiazki/web/template/book"
	"xiazki/web/template/books"
	"xiazki/web/template/components"
	"xiazki/web/template/reviews"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

func bookURL(id int64) string { return "/book/" + strconv.FormatInt(id, 10) }

// GetBooks lists books, filtered by ?q= (free text and tag: terms, see
// query.Parse) and ?status=. The search form swaps just the list
// (#book-list); everything else gets the full page.
func (h *Handler) GetBooks(c *echo.Context) error {
	f := database.BookFilter{Query: c.QueryParam("q"), Status: c.QueryParam("status")}
	user := currentUser(c)
	b, err := h.db.ListBooks(c.Request().Context(), user.ID, f.Apply(user.ID))
	if err != nil {
		return err
	}
	if c.Request().Header.Get("HX-Request") == "true" && c.Request().Header.Get("HX-Target") == "book-list" {
		return Render(c, components.BookList(b))
	}
	return Render(c, books.Show(books.Data{Books: b, Query: f.Query, Status: f.Status}))
}

func (h *Handler) GetPerson(c *echo.Context, id int64) error {
	ctx, user := c.Request().Context(), currentUser(c)
	p, b, err := h.db.GetPerson(ctx, id, user.ID)
	if err != nil {
		return err
	}
	return Render(c, author.Show(author.Data{Name: p.Name, RenameURL: Person.renameURL(id), Books: b}))
}

func (h *Handler) GetPublisher(c *echo.Context, id int64) error {
	ctx, user := c.Request().Context(), currentUser(c)
	p, b, err := h.db.GetPublisher(ctx, id, user.ID)
	if err != nil {
		return err
	}
	return Render(c, author.Show(author.Data{Name: p.Name, RenameURL: Publisher.renameURL(id), Books: b}))
}

func (h *Handler) GetSeries(c *echo.Context, id int64) error {
	ctx, user := c.Request().Context(), currentUser(c)
	s, b, err := h.db.GetSeries(ctx, id, user.ID)
	if err != nil {
		return err
	}
	return Render(c, author.Show(author.Data{Name: s.Name, RenameURL: Series.renameURL(id), Books: b}))
}

// ---- rename ----

// Named is a kind of named entry with its own page: a person, publisher or
// series.
type Named struct {
	kind database.NameKind
	path string // the page's URL without the id
}

var (
	Person    = Named{database.PersonNames, "/person/"}
	Publisher = Named{database.PublisherNames, "/publisher/"}
	Series    = Named{database.SeriesNames, "/series/"}
)

func (n Named) url(id int64) string       { return n.path + strconv.FormatInt(id, 10) }
func (n Named) renameURL(id int64) string { return n.url(id) + "/rename" }

// GetRename opens the modal renaming an entry of kind n.
func (h *Handler) GetRename(n Named) func(*echo.Context, int64) error {
	return func(c *echo.Context, id int64) error {
		name, err := h.db.EntryName(c.Request().Context(), n.kind, id)
		if err != nil {
			return err
		}
		return Render(c, author.RenameModal(author.RenameData{URL: n.renameURL(id), Name: name}))
	}
}

// PutRename renames an entry of kind n. A name another entry has combines the
// two, which the user must confirm first: only a request whose confirmed field
// repeats the name does it, else the modal asks.
func (h *Handler) PutRename(n Named) func(*echo.Context, int64) error {
	return func(c *echo.Context, id int64) error {
		ctx := c.Request().Context()
		name := strings.Join(strings.Fields(c.FormValue("name")), " ")
		if name == "" {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, i18n.T(ctx).Rename.Required)
		}
		newID, err := h.db.Rename(ctx, n.kind, id, name, c.FormValue("confirmed") == name)
		if taken := (*database.NameTakenError)(nil); errors.As(err, &taken) {
			return Render(c, author.RenameModal(author.RenameData{URL: n.renameURL(id), Name: name, Taken: taken}))
		} else if err != nil {
			return err
		}
		return HxRedirect(c, n.url(newID))
	}
}

func (h *Handler) GetBook(c *echo.Context, id int64) error {
	b, err := h.db.GetBook(c.Request().Context(), id, currentUser(c).ID)
	if err != nil {
		return err
	}
	return Render(c, book.Show(book.Data{Book: *b}))
}

func (h *Handler) DeleteBook(c *echo.Context, id int64) error {
	if _, err := h.db.NewDelete().Model((*model.Book)(nil)).Where("id = ?", id).Exec(c.Request().Context()); err != nil {
		return err
	}
	h.sweepCovers(c.Request().Context())
	return HxRedirect(c, "/books")
}

// ---- add / edit ----

// GetSuggest lists existing names for a book form field while it is typed in.
// htmx sends the field's whole value: in a comma separated field the last
// name is completed and the others aren't offered again.
func (h *Handler) GetSuggest(c *echo.Context) error {
	field := c.Param("field")
	if !database.ValidSuggestField(field) {
		return echo.ErrNotFound
	}
	term, exclude := c.QueryParam(field), []string(nil)
	if field != "publisher" && field != "series_name" {
		i := strings.LastIndex(term, ",")
		exclude = model.SplitNames(term[:max(i, 0)])
		term = term[i+1:]
	}
	term = strings.Join(strings.Fields(term), " ")
	if term == "" {
		return c.NoContent(http.StatusOK)
	}
	s, err := h.db.Suggest(c.Request().Context(), field, term, exclude, 8)
	if err != nil {
		return err
	}
	return Render(c, add_book.Suggestions(field, s))
}

func (h *Handler) GetAddBook(c *echo.Context) error {
	return Render(c, add_book.Show(add_book.Data{Op: add_book.Add}))
}

func (h *Handler) GetBookEdit(c *echo.Context, id int64) error {
	b, err := h.db.GetBook(c.Request().Context(), id, uuid.Nil)
	if err != nil {
		return err
	}
	return Render(c, add_book.Show(add_book.Data{Op: add_book.Edit, BookID: id, Values: add_book.BookToBookFormValues(*b)}))
}

func (h *Handler) PostAddBook(c *echo.Context) error { return h.saveBook(c, add_book.Add, 0) }
func (h *Handler) PutBookEdit(c *echo.Context, id int64) error {
	return h.saveBook(c, add_book.Edit, id)
}

// saveBook validates the book form and inserts (id == 0) or updates a book,
// re-rendering the form on validation errors.
func (h *Handler) saveBook(c *echo.Context, op add_book.Operation, id int64) error {
	var v add_book.BookFormValues
	if err := bind(c, &v); err != nil {
		return err
	}
	data := add_book.Data{Op: op, BookID: id, Errors: v.Validate(c.Request().Context())}
	if len(data.Errors) == 0 {
		if field, err := h.resolveCover(c, &v); err != nil {
			slog.Warn("save cover", "field", field, "error", err)
			data.Errors[field] = add_book.CoverError(c.Request().Context(), field, err)
		}
	}
	data.Values = v
	if len(data.Errors) == 0 {
		b := v.ToBook()
		b.ID = id
		var err error
		if id == 0 {
			err = h.db.InsertBook(c.Request().Context(), b)
		} else {
			err = h.db.UpdateBook(c.Request().Context(), b)
		}
		if err == nil {
			if id != 0 {
				h.sweepCovers(c.Request().Context()) // the old cover may be unused now
			}
			return HxRedirect(c, bookURL(b.ID))
		}
		if !errors.Is(err, database.ErrConflict) {
			return err
		}
		data.Errors["isbn13"] = add_book.ISBNTaken(c.Request().Context())
	}
	return Render(c, add_book.Form(data))
}

// resolveCover sets v.Cover from, in order: an uploaded file, the cover URL
// (downloaded now), the "remove" checkbox, or the existing cover. On error
// it returns the form field to report it on.
func (h *Handler) resolveCover(c *echo.Context, v *add_book.BookFormValues) (string, error) {
	fh, err := c.FormFile("cover_file")
	switch {
	case err == nil:
		f, err := fh.Open()
		if err != nil {
			return "cover_file", err
		}
		defer func() { _ = f.Close() }()
		if v.Cover, err = h.covers.Save(f); err != nil {
			return "cover_file", err
		}
	case !errors.Is(err, http.ErrMissingFile) && !errors.Is(err, http.ErrNotMultipart):
		return "cover_file", err
	case v.CoverURL != "":
		if v.Cover, err = h.covers.Fetch(c.Request().Context(), v.CoverURL); err != nil {
			return "cover_url", fmt.Errorf("couldn't download cover: %w", err)
		}
	case v.RemoveCover:
		v.Cover = ""
	}
	v.CoverURL = ""
	return "", nil
}

func (h *Handler) sweepCovers(ctx context.Context) {
	used, err := h.db.UsedCovers(ctx)
	if err == nil {
		err = h.covers.Sweep(used)
	}
	if err != nil {
		slog.Error("sweep covers", "error", err)
	}
}

// GetCover serves a stored cover; names are content hashes, so cache forever.
func (h *Handler) GetCover(c *echo.Context) error {
	name := c.Param("name")
	if !covers.ValidName(name) {
		return echo.ErrNotFound
	}
	c.Response().Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	return c.FileFS(name, os.DirFS(h.covers.Dir))
}

// ---- reviews ----

func (h *Handler) GetBookReviews(c *echo.Context, id int64) error {
	ctx, uid := c.Request().Context(), currentUser(c).ID
	b, err := h.db.GetBook(ctx, id, uid)
	if err != nil {
		return err
	}
	own, others, err := h.db.GetReviews(ctx, id, uid)
	if err != nil {
		return err
	}
	stats, err := h.db.ReviewStats(ctx, id, uid)
	if err != nil {
		return err
	}
	return Render(c, reviews.Show(reviews.Data{Book: b, UserReview: own, OtherReviews: others, Stats: stats}))
}

func (h *Handler) GetBookStats(c *echo.Context, bookID int64) error {
	stats, err := h.db.ReviewStats(c.Request().Context(), bookID, currentUser(c).ID)
	if err != nil {
		return err
	}
	return Render(c, book.Stats(bookID, *stats))
}

// postReview upserts the user's rating (and opinion if withOpinion).
func (h *Handler) postReview(c *echo.Context, id int64, withOpinion bool) error {
	rating, err := strconv.ParseInt(c.FormValue("rating"), 10, 64)
	if err != nil || rating < 0 || rating > 10 {
		return echo.ErrBadRequest
	}
	r := &model.Review{UserID: currentUser(c).ID, BookID: id, Rating: rating, Opinion: c.FormValue("opinion")}
	return h.db.UpsertReview(c.Request().Context(), r, withOpinion)
}

func (h *Handler) PostBookRate(c *echo.Context, id int64) error {
	if err := h.postReview(c, id, false); err != nil {
		return err
	}
	return h.GetBookStats(c, id)
}

func (h *Handler) PostBookReview(c *echo.Context, id int64) error {
	if err := h.postReview(c, id, true); err != nil {
		return err
	}
	return HxRedirect(c, bookURL(id)+"/reviews")
}

// GetBookReviewDelete opens the modal confirming the review's deletion.
func (h *Handler) GetBookReviewDelete(c *echo.Context, id int64) error {
	b, err := h.db.GetBook(c.Request().Context(), id, currentUser(c).ID)
	if err != nil {
		return err
	}
	return Render(c, reviews.ConfirmDelete(b))
}

func (h *Handler) DeleteBookReview(c *echo.Context, id int64) error {
	if err := h.db.DeleteReview(c.Request().Context(), currentUser(c).ID, id); err != nil {
		return err
	}
	return HxRedirect(c, bookURL(id)+"/reviews")
}

// ---- events ----

func (h *Handler) GetBookAddEvent(c *echo.Context, id int64) error {
	return Render(c, book.AddEventModal(id))
}

func (h *Handler) PostBookAddEvent(c *echo.Context, id int64) error {
	var v book.EventFormValues
	if err := bind(c, &v); err != nil {
		return err
	}
	e, err := v.ToEvent(c.Request().Context())
	if err != nil {
		return echo.NewHTTPError(http.StatusUnprocessableEntity, err.Error())
	}
	e.UserID, e.BookID = currentUser(c).ID, id
	if err := h.db.InsertEvent(c.Request().Context(), e); errors.Is(err, database.ErrEventConflict) {
		return echo.NewHTTPError(http.StatusUnprocessableEntity, book.EventConflict(c.Request().Context()))
	} else if err != nil {
		return err
	}
	return HxRedirect(c, bookURL(id))
}

func (h *Handler) PostBookToRead(c *echo.Context, id int64) error {
	return h.setToRead(c, id, true)
}

func (h *Handler) DeleteBookToRead(c *echo.Context, id int64) error {
	return h.setToRead(c, id, false)
}

// setToRead toggles the book on the user's to-read shelf and re-renders the
// shelf button.
func (h *Handler) setToRead(c *echo.Context, id int64, on bool) error {
	ctx, user := c.Request().Context(), currentUser(c)
	if _, err := h.db.GetBook(ctx, id, user.ID); err != nil {
		return err
	}
	if err := h.db.SetToRead(ctx, user.ID, id, on); err != nil {
		return err
	}
	return Render(c, book.ToReadButton(id, on))
}

func (h *Handler) DeleteEvent(c *echo.Context, id int64) error {
	if err := h.db.DeleteEvent(c.Request().Context(), id, currentUser(c).ID); err != nil {
		return err
	}
	c.Response().Header().Set("HX-Refresh", "true")
	return c.NoContent(http.StatusOK)
}
