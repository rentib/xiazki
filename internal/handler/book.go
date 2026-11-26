package handler

import (
	"net/http"
	"strconv"

	"xiazki/internal/model"
	"xiazki/web/template/book"

	"github.com/labstack/echo/v4"
)

func (h *Handler) GetBook(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid book ID")
	}
	user, err := h.currentUser(c)
	if err != nil {
		return err
	}
	b, err := h.db.GetBook(c.Request().Context(), id, user.ID)
	if err != nil {
		c.Logger().Error("Failed to fetch book details: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to fetch book details")
	}
	return Render(c, book.Show(book.Data{Book: *b}))
}

func (h *Handler) DeleteBook(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid book ID")
	}
	user, err := h.currentUser(c)
	if err != nil {
		return err
	}
	if !user.IsAdmin() {
		return echo.NewHTTPError(http.StatusForbidden, "Only admins can delete books")
	}
	if _, err := h.db.NewDelete().Model((*model.Book)(nil)).Where("id = ?", id).Exec(c.Request().Context()); err != nil {
		c.Logger().Error("Failed to delete book: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to delete book")
	}
	return HxRedirect(c, "/books")
}

func (h *Handler) PostBookRate(c echo.Context) error {
	rating, err := strconv.ParseInt(c.FormValue("rating"), 10, 64)
	if err != nil || rating < 0 || rating > 10 {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid rating value")
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid book ID")
	}
	user, err := h.currentUser(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	if err := h.db.UpsertReview(ctx, &model.Review{UserID: user.ID, BookID: id, Rating: rating}, false); err != nil {
		c.Logger().Error("Failed to submit rating: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to submit rating")
	}
	stats, err := h.db.ReviewStats(ctx, id, user.ID)
	if err != nil {
		c.Logger().Error("Failed to fetch book stats: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to fetch book stats")
	}
	return Render(c, book.Stats(id, *stats))
}
