package handler

import (
	"net/http"
	"strconv"

	"xiazki/internal/model"
	"xiazki/web/template/book"
	"xiazki/web/template/opinions"

	"github.com/labstack/echo/v4"
)

func (h *Handler) GetBookOpinions(c echo.Context) error {
	bookID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid book ID")
	}
	user, err := h.currentUser(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	b, err := h.db.GetBook(ctx, bookID, user.ID)
	if err != nil {
		c.Logger().Error("Failed to fetch book details: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to fetch book details")
	}
	own, others, err := h.db.GetReviews(ctx, bookID, user.ID)
	if err != nil {
		c.Logger().Error("Failed to fetch reviews: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to fetch reviews")
	}
	stats, err := h.db.ReviewStats(ctx, bookID, user.ID)
	if err != nil {
		c.Logger().Error("Failed to fetch book stats: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to fetch book stats")
	}
	return Render(c, opinions.Show(opinions.Data{Book: b, UserReview: own, OtherReviews: others, Stats: stats}))
}

func (h *Handler) GetBookStats(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid book ID")
	}
	user, err := h.currentUser(c)
	if err != nil {
		return err
	}
	stats, err := h.db.ReviewStats(c.Request().Context(), id, user.ID)
	if err != nil {
		c.Logger().Error("Failed to fetch book stats: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to fetch book stats")
	}
	return Render(c, book.Stats(id, *stats))
}

func (h *Handler) PostBookReview(c echo.Context) error {
	rating, err := strconv.ParseInt(c.FormValue("rating"), 10, 64)
	if err != nil || rating < 0 || rating > 10 {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid rating value")
	}
	idStr := c.Param("id")
	bookID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid book ID")
	}
	user, err := h.currentUser(c)
	if err != nil {
		return err
	}
	r := &model.Review{UserID: user.ID, BookID: bookID, Rating: rating, Opinion: c.FormValue("opinion")}
	if err := h.db.UpsertReview(c.Request().Context(), r, true); err != nil {
		c.Logger().Error("Failed to submit review: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to submit review")
	}
	return HxRedirect(c, "/book/"+idStr+"/opinions")
}
