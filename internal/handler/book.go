package handler

import (
	"errors"
	"net/http"
	"strconv"

	"xiazki/internal/database"
	"xiazki/internal/model"
	"xiazki/web/template/add_book"
	"xiazki/web/template/author"
	"xiazki/web/template/book"
	"xiazki/web/template/books"
	"xiazki/web/template/opinions"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

func bookURL(id int64) string { return "/book/" + strconv.FormatInt(id, 10) }

func (h *Handler) GetBooks(c echo.Context) error {
	b, err := h.db.ListBooks(c.Request().Context(), currentUser(c).ID, nil)
	if err != nil {
		return err
	}
	return Render(c, books.Show(books.Data{Books: b}))
}

func (h *Handler) GetPerson(c echo.Context) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	ctx, user := c.Request().Context(), currentUser(c)
	p, b, err := h.db.GetPerson(ctx, id, user.ID)
	if err != nil {
		return err
	}
	data := author.Data{Person: p, Books: b}
	if user.IsAdmin() {
		if data.People, err = h.db.ListPeople(ctx, id); err != nil {
			return err
		}
	}
	return Render(c, author.Show(data))
}

func (h *Handler) GetBook(c echo.Context) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	b, err := h.db.GetBook(c.Request().Context(), id, currentUser(c).ID)
	if err != nil {
		return err
	}
	return Render(c, book.Show(book.Data{Book: *b}))
}

func (h *Handler) DeleteBook(c echo.Context) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	if _, err := h.db.NewDelete().Model((*model.Book)(nil)).Where("id = ?", id).Exec(c.Request().Context()); err != nil {
		return err
	}
	return HxRedirect(c, "/books")
}

// ---- add / edit ----

func (h *Handler) GetAddBook(c echo.Context) error {
	return Render(c, add_book.Show(add_book.Data{Op: add_book.Add}))
}

func (h *Handler) GetBookEdit(c echo.Context) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	b, err := h.db.GetBook(c.Request().Context(), id, uuid.Nil)
	if err != nil {
		return err
	}
	return Render(c, add_book.Show(add_book.Data{Op: add_book.Edit, BookID: id, Values: add_book.BookToBookFormValues(*b)}))
}

func (h *Handler) PostAddBook(c echo.Context) error { return h.saveBook(c, add_book.Add, 0) }

func (h *Handler) PutBookEdit(c echo.Context) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	return h.saveBook(c, add_book.Edit, id)
}

// saveBook validates the book form and inserts (id == 0) or updates a book,
// re-rendering the form on validation errors.
func (h *Handler) saveBook(c echo.Context, op add_book.Operation, id int64) error {
	var v add_book.BookFormValues
	if err := c.Bind(&v); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid form data")
	}
	data := add_book.Data{Op: op, BookID: id, Values: v, Errors: v.Validate()}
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
			return HxRedirect(c, bookURL(b.ID))
		}
		if !errors.Is(err, database.ErrConflict) {
			return err
		}
		data.Errors["isbn13"] = "A book with this ISBN already exists"
	}
	if op == add_book.Edit {
		return Render(c, add_book.FormEdit(data))
	}
	return Render(c, add_book.FormAdd(data))
}

// ---- reviews ----

func (h *Handler) GetBookOpinions(c echo.Context) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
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
	return Render(c, opinions.Show(opinions.Data{Book: b, UserReview: own, OtherReviews: others, Stats: stats}))
}

func (h *Handler) GetBookStats(c echo.Context) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	return h.renderStats(c, id)
}

func (h *Handler) renderStats(c echo.Context, bookID int64) error {
	stats, err := h.db.ReviewStats(c.Request().Context(), bookID, currentUser(c).ID)
	if err != nil {
		return err
	}
	return Render(c, book.Stats(bookID, *stats))
}

// postReview upserts the user's rating (and opinion if withOpinion).
func (h *Handler) postReview(c echo.Context, withOpinion bool) (int64, error) {
	id, err := idParam(c, "id")
	if err != nil {
		return 0, err
	}
	rating, err := strconv.ParseInt(c.FormValue("rating"), 10, 64)
	if err != nil || rating < 0 || rating > 10 {
		return 0, echo.NewHTTPError(http.StatusBadRequest, "Invalid rating")
	}
	r := &model.Review{UserID: currentUser(c).ID, BookID: id, Rating: rating, Opinion: c.FormValue("opinion")}
	return id, h.db.UpsertReview(c.Request().Context(), r, withOpinion)
}

func (h *Handler) PostBookRate(c echo.Context) error {
	id, err := h.postReview(c, false)
	if err != nil {
		return err
	}
	return h.renderStats(c, id)
}

func (h *Handler) PostBookReview(c echo.Context) error {
	id, err := h.postReview(c, true)
	if err != nil {
		return err
	}
	return HxRedirect(c, bookURL(id)+"/opinions")
}

// ---- events ----

func (h *Handler) GetBookAddEvent(c echo.Context) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	return Render(c, book.AddEventModal(id))
}

func (h *Handler) PostBookAddEvent(c echo.Context) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	var v book.EventFormValues
	if err := c.Bind(&v); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid form data")
	}
	e, err := v.ToEvent()
	if err != nil {
		return echo.NewHTTPError(http.StatusUnprocessableEntity, err.Error())
	}
	e.UserID, e.BookID = currentUser(c).ID, id
	if err := h.db.InsertEvent(c.Request().Context(), e); errors.Is(err, database.ErrEventConflict) {
		return echo.NewHTTPError(http.StatusUnprocessableEntity, "That date conflicts with your other events for this book")
	} else if err != nil {
		return err
	}
	return HxRedirect(c, bookURL(id))
}

func (h *Handler) DeleteEvent(c echo.Context) error {
	id, err := idParam(c, "id")
	if err != nil {
		return err
	}
	if err := h.db.DeleteEvent(c.Request().Context(), id, currentUser(c).ID); err != nil {
		return err
	}
	c.Response().Header().Set("HX-Refresh", "true")
	return c.NoContent(http.StatusOK)
}
