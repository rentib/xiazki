package handler

// NOTE: https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html

import (
	"database/sql"
	"errors"
	"net/http"
	"sync"
	"time"

	"xiazki/internal/database"
	"xiazki/internal/model"
	"xiazki/web/template/auth"
	"xiazki/web/template/profile"

	"github.com/labstack/echo/v5"
)

const (
	sessionCookie = "session"
	sessionTTL    = 14 * 24 * time.Hour
	userKey       = "user"
)

// dummyUser is checked against when the username doesn't exist, so a failed
// login takes the same time either way. It is disabled, so it never matches.
var dummyUser = sync.OnceValue(func() *model.User {
	u := &model.User{Disabled: true}
	_ = u.SetPassword("not a real password")
	return u
})

func (h *Handler) setSessionCookie(c *echo.Context, token string, maxAge int) {
	c.SetCookie(&http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handler) startSession(c *echo.Context, u *model.User) error {
	token, err := h.db.CreateSession(c.Request().Context(), u.ID, sessionTTL)
	if err != nil {
		return err
	}
	h.setSessionCookie(c, token, int(sessionTTL.Seconds()))
	return nil
}

func sessionToken(c *echo.Context) string {
	if ck, err := c.Cookie(sessionCookie); err == nil {
		return ck.Value
	}
	return ""
}

// currentUser is the logged-in user, or nil. Routes behind RequireAuth may
// assume it is non-nil.
func currentUser(c *echo.Context) *model.User {
	u, _ := c.Get(userKey).(*model.User)
	return u
}

// Username is the logged-in user's name, or "" (for request logs).
func Username(c *echo.Context) string {
	if u := currentUser(c); u != nil {
		return u.Username
	}
	return ""
}

func isHX(c *echo.Context) bool { return c.Request().Header.Get("HX-Request") == "true" }

// LoadUser resolves the session cookie to a user for every request.
func (h *Handler) LoadUser(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if token := sessionToken(c); token != "" {
			u, err := h.db.UserBySession(c.Request().Context(), token, sessionTTL)
			switch {
			case err == nil:
				c.Set(userKey, u)
			case errors.Is(err, sql.ErrNoRows):
				h.setSessionCookie(c, "", -1)
			default:
				return err
			}
		}
		return next(c)
	}
}

func (h *Handler) RequireAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if currentUser(c) != nil {
			return next(c)
		}
		if isHX(c) {
			c.Response().Header().Set("HX-Redirect", "/login")
			return c.NoContent(http.StatusUnauthorized)
		}
		return c.Redirect(http.StatusSeeOther, "/login")
	}
}

// RequireHX rejects requests not made by htmx (fragments/mutations).
func (h *Handler) RequireHX(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if !isHX(c) {
			return echo.NewHTTPError(http.StatusBadRequest, "htmx request required")
		}
		return next(c)
	}
}

func (h *Handler) RequireAdmin(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if u := currentUser(c); u == nil || !u.IsAdmin() {
			return echo.NewHTTPError(http.StatusForbidden, "Admins only")
		}
		return next(c)
	}
}

func (h *Handler) registrationOpen(c *echo.Context) (bool, error) {
	if h.cfg.OpenRegistration {
		return true, nil
	}
	has, err := h.db.HasUsers(c.Request().Context())
	return !has, err
}

type AuthForm struct {
	Username string `form:"username"`
	Password string `form:"password"`
	Confirm  string `form:"confirm"` // register only
}

func (h *Handler) GetLogin(c *echo.Context) error {
	if currentUser(c) != nil {
		return c.Redirect(http.StatusSeeOther, "/books")
	}
	if h.cfg.OIDC != nil {
		return Render(c, auth.Show(auth.Data{Op: auth.Login, OIDC: true}))
	}
	// Nobody can sign in before the first account exists.
	if first, err := h.firstUser(c); err != nil {
		return err
	} else if first {
		return c.Redirect(http.StatusSeeOther, "/register")
	}
	return Render(c, auth.Show(auth.Data{Op: auth.Login, RegistrationOpen: h.cfg.OpenRegistration}))
}

func (h *Handler) GetRegister(c *echo.Context) error {
	if currentUser(c) != nil {
		return c.Redirect(http.StatusSeeOther, "/books")
	}
	if open, err := h.registrationOpen(c); err != nil {
		return err
	} else if !open {
		return c.Redirect(http.StatusSeeOther, "/login")
	}
	first, err := h.firstUser(c)
	if err != nil {
		return err
	}
	return Render(c, auth.Show(auth.Data{Op: auth.Register, FirstUser: first}))
}

// firstUser reports whether no account exists yet (the next one is admin).
func (h *Handler) firstUser(c *echo.Context) (bool, error) {
	has, err := h.db.HasUsers(c.Request().Context())
	return !has, err
}

// createUser binds and validates a username/password form and creates the
// user. Validation problems come back as form errors (u is then nil).
// With confirm, the form's "confirm" field must repeat the password.
func (h *Handler) createUser(c *echo.Context, confirm bool) (u *model.User, form AuthForm, errs map[string]string, err error) {
	if err = bind(c, &form); err != nil {
		return
	}
	errs = map[string]string{}
	if msg := model.ValidateUsername(form.Username); msg != "" {
		errs["username"] = msg
	}
	if msg := model.ValidatePassword(form.Password); msg != "" {
		errs["password"] = msg
	}
	if confirm && form.Confirm != form.Password {
		errs["confirm"] = "Passwords don't match"
	}
	if len(errs) > 0 {
		return
	}
	u = &model.User{Username: form.Username}
	if err = u.SetPassword(form.Password); err != nil {
		return
	}
	if err = h.db.CreateUser(c.Request().Context(), u); errors.Is(err, database.ErrConflict) {
		u, err, errs["username"] = nil, nil, "Username already taken"
	}
	return
}

func (h *Handler) PostRegister(c *echo.Context) error {
	if open, err := h.registrationOpen(c); err != nil {
		return err
	} else if !open {
		return Render(c, auth.Form(auth.Data{Op: auth.Register, Errors: map[string]string{"username": "Registration is closed"}}))
	}
	u, form, errs, err := h.createUser(c, true)
	if err != nil {
		return err
	}
	if u == nil {
		return Render(c, auth.Form(auth.Data{Op: auth.Register, Values: map[string]string{"username": form.Username}, Errors: errs}))
	}
	if err := h.startSession(c, u); err != nil {
		return err
	}
	return HxRedirect(c, "/books")
}

func (h *Handler) PostLogin(c *echo.Context) error {
	var form AuthForm
	if err := bind(c, &form); err != nil {
		return err
	}
	u, err := h.db.UserByName(c.Request().Context(), form.Username)
	if errors.Is(err, sql.ErrNoRows) {
		u = dummyUser()
	} else if err != nil {
		return err
	}
	// CheckPassword first so it always runs (constant-ish time).
	if !u.CheckPassword(form.Password) || u.Disabled {
		return Render(c, auth.Form(auth.Data{
			Op:     auth.Login,
			Values: map[string]string{"username": form.Username},
			Errors: map[string]string{"password": "Invalid username or password"},
		}))
	}
	if err := h.startSession(c, u); err != nil {
		return err
	}
	return HxRedirect(c, "/books")
}

func (h *Handler) PostLogout(c *echo.Context) error {
	if token := sessionToken(c); token != "" {
		if err := h.db.DeleteSession(c.Request().Context(), token); err != nil {
			return err
		}
	}
	h.setSessionCookie(c, "", -1)
	return HxRedirect(c, "/login")
}

func (h *Handler) GetProfile(c *echo.Context) error {
	return Render(c, profile.Show(profile.Data{User: currentUser(c), SSO: h.cfg.OIDC != nil}))
}

func (h *Handler) PostUserChangePassword(c *echo.Context) error {
	user := currentUser(c)
	var v profile.ChangePasswordFormValues
	if err := bind(c, &v); err != nil {
		return err
	}
	if errs := v.Validate(c.Request().Context(), user); len(errs) > 0 {
		// don't echo passwords back into the form
		return Render(c, profile.ChangePasswordForm(profile.Data{User: user, Errors: errs}))
	}
	if err := user.SetPassword(v.NewPassword); err != nil {
		return err
	}
	ctx := c.Request().Context()
	if err := h.db.UpdateUser(ctx, user, "password"); err != nil {
		return err
	}
	// log out everywhere else
	if err := h.db.DeleteUserSessions(ctx, user.ID, sessionToken(c)); err != nil {
		return err
	}
	Toast(c, "Password changed")
	return Render(c, profile.ChangePasswordForm(profile.Data{User: user}))
}

func (h *Handler) PostUserTheme(c *echo.Context) error {
	user := currentUser(c)
	palette, mode := c.FormValue("palette"), c.FormValue("mode")
	if !model.ValidTheme(palette, mode) {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid theme")
	}
	user.Palette, user.Mode = palette, mode
	if err := h.db.UpdateUser(c.Request().Context(), user, "palette", "mode"); err != nil {
		return err
	}
	c.Response().Header().Set("HX-Refresh", "true")
	return c.NoContent(http.StatusNoContent)
}
