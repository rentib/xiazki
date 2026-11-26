package handler

import (
	"net/http"
	"strconv"

	"xiazki/web/template/author"
	"xiazki/web/template/books"

	"github.com/labstack/echo/v4"
)

func (h *Handler) GetBooks(c echo.Context) error {
	user, err := h.currentUser(c)
	if err != nil {
		return err
	}
	b, err := h.db.ListBooks(c.Request().Context(), user.ID, nil)
	if err != nil {
		c.Logger().Error("Failed to fetch books: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to fetch books")
	}
	return Render(c, books.Show(books.Data{Books: b}))
}

func (h *Handler) GetPerson(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid person ID")
	}
	user, err := h.currentUser(c)
	if err != nil {
		return err
	}
	p, b, err := h.db.GetPerson(c.Request().Context(), id, user.ID)
	if err != nil {
		c.Logger().Error("Failed to fetch person: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to fetch person")
	}
	return Render(c, author.Show(author.Data{Person: p, Books: b}))
}
