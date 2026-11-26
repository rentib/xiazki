package handler

import (
	"errors"
	"net/http"
	"strconv"

	"xiazki/internal/database"
	"xiazki/web/template/add_book"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

func (h *Handler) GetAddBook(c echo.Context) error {
	return Render(c, add_book.Show(add_book.Data{Op: add_book.Add}))
}

func (h *Handler) PostAddBook(c echo.Context) error {
	var bfv add_book.BookFormValues
	if err := c.Bind(&bfv); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid form data")
	}
	data := add_book.Data{Op: add_book.Add, Values: bfv, Errors: bfv.Validate()}
	if len(data.Errors) == 0 {
		b := bfv.ToBook()
		err := h.db.InsertBook(c.Request().Context(), b)
		if err == nil {
			return HxRedirect(c, "/book/"+strconv.FormatInt(b.ID, 10))
		}
		if !errors.Is(err, database.ErrConflict) {
			c.Logger().Error("Failed to add book: ", err)
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to add book")
		}
		data.Errors["isbn13"] = "A book with this ISBN already exists"
	}
	return Render(c, add_book.FormAdd(data))
}

func (h *Handler) GetBookEdit(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid book ID")
	}
	b, err := h.db.GetBook(c.Request().Context(), id, uuid.Nil)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to fetch book details")
	}
	return Render(c, add_book.Show(add_book.Data{
		Op:     add_book.Edit,
		Values: add_book.BookToBookFormValues(*b),
		BookID: b.ID,
	}))
}

func (h *Handler) PutBookEdit(c echo.Context) error {
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid book ID")
	}
	var bfv add_book.BookFormValues
	if err := c.Bind(&bfv); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid form data")
	}
	data := add_book.Data{Op: add_book.Edit, BookID: id, Values: bfv, Errors: bfv.Validate()}
	if len(data.Errors) == 0 {
		b := bfv.ToBook()
		b.ID = id
		err := h.db.UpdateBook(c.Request().Context(), b)
		if err == nil {
			return HxRedirect(c, "/book/"+idStr)
		}
		if !errors.Is(err, database.ErrConflict) {
			c.Logger().Error("Failed to update book: ", err)
			return echo.NewHTTPError(http.StatusInternalServerError, "Failed to update book")
		}
		data.Errors["isbn13"] = "Another book with this ISBN already exists"
	}
	return Render(c, add_book.FormEdit(data))
}
