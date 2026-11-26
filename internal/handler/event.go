package handler

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"xiazki/internal/database"
	"xiazki/web/template/book"

	"github.com/labstack/echo/v4"
)

func (h *Handler) GetBookAddEvent(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid book ID")
	}
	return Render(c, book.AddEventModal(id))
}

func (h *Handler) PostBookAddEvent(c echo.Context) error {
	var efv book.EventFormValues
	if err := c.Bind(&efv); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid form data")
	}
	if err := efv.Validate(); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	idStr := c.Param("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid book ID")
	}
	user, err := h.currentUser(c)
	if err != nil {
		return err
	}
	e := efv.ToEvent()
	e.UserID, e.BookID = user.ID, id
	// TODO(phase 6): show conflicts in the modal
	if err := h.db.InsertEvent(c.Request().Context(), e); err != nil {
		if errors.Is(err, database.ErrEventConflict) {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, err.Error())
		}
		c.Logger().Error("Failed to add event: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to add event")
	}
	return HxRedirect(c, "/book/"+idStr)
}

func (h *Handler) DeleteEvent(c echo.Context) error {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid event ID")
	}
	user, err := h.currentUser(c)
	if err != nil {
		return err
	}
	if err := h.db.DeleteEvent(c.Request().Context(), id, user.ID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return echo.NewHTTPError(http.StatusNotFound, "Event not found")
		}
		c.Logger().Error("Failed to delete event: ", err)
		return echo.NewHTTPError(http.StatusInternalServerError, "Failed to delete event")
	}
	return HxRedirect(c, c.Request().Referer())
}
