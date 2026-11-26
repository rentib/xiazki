package handler

import (
	"errors"
	"net/http"
	"strconv"

	"xiazki/internal/database"
	"xiazki/internal/model"
	"xiazki/web/template/admin"

	"github.com/google/uuid"
	"github.com/labstack/echo/v4"
)

func (h *Handler) renderUsers(c echo.Context, full bool, data admin.Data) error {
	users, err := h.db.ListUsers(c.Request().Context())
	if err != nil {
		return err
	}
	data.Users, data.Me = users, currentUser(c)
	if full {
		return Render(c, admin.Show(data))
	}
	return Render(c, admin.Users(data))
}

func (h *Handler) GetAdmin(c echo.Context) error { return h.renderUsers(c, true, admin.Data{}) }

func (h *Handler) PostAdminUser(c echo.Context) error {
	var form AuthForm
	if err := c.Bind(&form); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid form data")
	}
	data := admin.Data{Values: map[string]string{"username": form.Username}, Errors: map[string]string{}}
	if msg := model.ValidateUsername(form.Username); msg != "" {
		data.Errors["username"] = msg
	}
	if msg := model.ValidatePassword(form.Password); msg != "" {
		data.Errors["password"] = msg
	}
	if len(data.Errors) == 0 {
		u := &model.User{Username: form.Username}
		if err := u.SetPassword(form.Password); err != nil {
			return err
		}
		err := h.db.CreateUser(c.Request().Context(), u)
		switch {
		case errors.Is(err, database.ErrConflict):
			data.Errors["username"] = "Username already taken"
		case err != nil:
			return err
		default:
			Toast(c, "Created "+u.Username)
			data = admin.Data{}
		}
	}
	return h.renderUsers(c, false, data)
}

func (h *Handler) PostAdminUserDisabled(c echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid id")
	}
	if id == currentUser(c).ID {
		return echo.NewHTTPError(http.StatusBadRequest, "You can't disable yourself")
	}
	disabled, err := strconv.ParseBool(c.FormValue("disabled"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid value")
	}
	if err := h.db.SetUserDisabled(c.Request().Context(), id, disabled); err != nil {
		return err
	}
	return h.renderUsers(c, false, admin.Data{})
}

// PostPersonMerge merges person :id into the person given as "into".
func (h *Handler) PostPersonMerge(c echo.Context) error {
	dup, err := idParam(c, "id")
	if err != nil {
		return err
	}
	keep, err := strconv.ParseInt(c.FormValue("into"), 10, 64)
	if err != nil || keep == dup {
		return echo.NewHTTPError(http.StatusBadRequest, "Pick another person to merge into")
	}
	if err := h.db.MergePeople(c.Request().Context(), keep, dup); err != nil {
		return err
	}
	return HxRedirect(c, "/person/"+strconv.FormatInt(keep, 10))
}
