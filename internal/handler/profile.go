package handler

import (
	"net/http"

	"xiazki/web/template/profile"

	"github.com/labstack/echo/v4"
)

func (h *Handler) GetProfile(c echo.Context) error {
	user := currentUser(c)

	return Render(c, profile.Show(profile.Data{User: user}))
}

func (h *Handler) PostUserChangePassword(c echo.Context) error {
	user := currentUser(c)

	var cpfv profile.ChangePasswordFormValues
	if err := c.Bind(&cpfv); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid form data")
	}

	if errors := cpfv.Validate(user); len(errors) > 0 {
		// don't echo passwords back into the form
		return Render(c, profile.ChangePasswordForm(profile.Data{User: user, Errors: errors}))
	}
	if err := user.SetPassword(cpfv.NewPassword); err != nil {
		return err
	}
	ctx := c.Request().Context()
	if err := h.db.UpdatePassword(ctx, user); err != nil {
		return err
	}
	// log out everywhere else
	if err := h.db.DeleteUserSessions(ctx, user.ID, sessionToken(c)); err != nil {
		return err
	}
	// TODO: flash message "Password changed successfully"
	return HxRedirect(c, "/profile")
}
