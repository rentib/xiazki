package handler

import (
	"net/http"
	"strconv"

	"xiazki/web/template/admin"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

func (h *Handler) renderUsers(c *echo.Context, full bool, data admin.Data) error {
	users, err := h.db.ListUsers(c.Request().Context())
	if err != nil {
		return err
	}
	data.Users, data.Me, data.SSO = users, currentUser(c), h.cfg.OIDC != nil
	if full {
		return Render(c, admin.Show(data))
	}
	return Render(c, admin.Users(data))
}

func (h *Handler) GetAdmin(c *echo.Context) error { return h.renderUsers(c, true, admin.Data{}) }

func (h *Handler) PostAdminUser(c *echo.Context) error {
	u, form, errs, err := h.createUser(c, false)
	if err != nil {
		return err
	}
	data := admin.Data{Values: map[string]string{"username": form.Username}, Errors: errs}
	if u != nil {
		Toast(c, "Created "+u.Username)
		data = admin.Data{}
	}
	return h.renderUsers(c, false, data)
}

func (h *Handler) PostAdminUserDisabled(c *echo.Context) error {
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
