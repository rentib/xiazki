package handler

import (
	"net/http"
	"slices"
	"time"

	"xiazki/internal/model"
	"xiazki/web/template/auth"

	"github.com/labstack/echo/v5"
)

// SSO login via OpenID Connect; the protocol lives in internal/oidc.

const oidcFlowCookie = "oidc_flow"

func (h *Handler) setOIDCFlowCookie(c *echo.Context, flow string, maxAge int) {
	c.SetCookie(&http.Cookie{
		Name:     oidcFlowCookie,
		Value:    flow,
		Path:     "/auth/oidc",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode, // must survive the provider's redirect back
	})
}

func (h *Handler) GetOIDCLogin(c *echo.Context) error {
	url, flow, err := h.cfg.OIDC.Start(c.Request().Context())
	if err != nil {
		return h.oidcFailed(c, err)
	}
	h.setOIDCFlowCookie(c, flow, int((10 * time.Minute).Seconds()))
	return c.Redirect(http.StatusSeeOther, url)
}

func (h *Handler) GetOIDCCallback(c *echo.Context) error {
	var flow string
	if ck, err := c.Cookie(oidcFlowCookie); err == nil {
		flow = ck.Value
	}
	h.setOIDCFlowCookie(c, "", -1)

	ctx := c.Request().Context()
	id, err := h.cfg.OIDC.Finish(ctx, flow, c.QueryParams())
	if err != nil {
		return h.oidcFailed(c, err)
	}
	if msg := auth.UsernameError(ctx, id.Username); msg != "" {
		return h.oidcFailed(c, echo.NewHTTPError(http.StatusBadRequest, "username "+id.Username+": "+msg))
	}
	var role model.Role
	switch {
	case slices.Contains(id.Groups, h.cfg.OIDCAdminGroup):
		role = model.RoleAdmin
	case slices.Contains(id.Groups, h.cfg.OIDCUserGroup):
		role = model.RoleUser
	default:
		return h.oidcFailed(c, echo.NewHTTPError(http.StatusForbidden, id.Username+" is in neither SSO group"))
	}
	u, err := h.db.UserForOIDC(ctx, id.Subject, id.Username, role)
	if err != nil {
		return h.oidcFailed(c, err)
	}
	if u.Disabled {
		return h.oidcFailed(c, echo.NewHTTPError(http.StatusForbidden, "user "+u.Username+" is disabled"))
	}
	if err := h.startSession(c, u); err != nil {
		return err
	}
	return c.Redirect(http.StatusSeeOther, "/books")
}

// oidcFailed logs the details and shows the login page with a generic error.
func (h *Handler) oidcFailed(c *echo.Context, err error) error {
	c.Logger().Warn("sso login failed", "error", err)
	c.Response().WriteHeader(http.StatusUnauthorized)
	return Render(c, auth.Show(auth.Data{Op: auth.Login, OIDC: true, Error: auth.SSOFailed(c.Request().Context())}))
}
