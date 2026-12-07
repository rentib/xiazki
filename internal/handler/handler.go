package handler

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"xiazki/internal/covers"
	"xiazki/internal/database"
	"xiazki/internal/i18n"
	"xiazki/internal/model"
	"xiazki/internal/oidc"
	"xiazki/internal/services/amazon"
	"xiazki/internal/services/bibliotekanarodowa"
	"xiazki/internal/services/googlebooks"
	"xiazki/internal/services/hardcover"
	"xiazki/internal/services/lubimyczytac"
	"xiazki/internal/services/openlibrary"
	"xiazki/web/template/layout"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v5"
)

// Fetcher looks a book up by (normalized, valid) ISBN. It returns
// httpjson.ErrNotFound when the source has no match.
type Fetcher interface {
	Name() string
	GetISBN(ctx context.Context, isbn string) (*model.Book, error)
}

// Searcher is a Fetcher that can also look books up by title and/or author
// (at least one non-empty), returning up to limit best matches first.
type Searcher interface {
	Search(ctx context.Context, title, author string, limit int) ([]*model.Book, error)
}

// Identifier is a Fetcher whose site can't be searched by ISBN: given the
// title and author another source found for the ISBN, it finds the book and
// checks the ISBN is the book's or one of its editions'. Its GetISBN never
// finds anything.
type Identifier interface {
	Identify(ctx context.Context, isbn, title, author string) (*model.Book, error)
}

// CoverFinder looks only for a cover image URL by (normalized, valid) ISBN.
// It returns httpjson.ErrNotFound when it has none.
type CoverFinder interface {
	CoverURL(ctx context.Context, isbn string) (string, error)
}

type Config struct {
	CoversDir         string // where cover images are stored
	GoogleBooksAPIKey string
	HardcoverAPIKey   string // Hardcover is skipped when empty
	SecureCookies     bool   // set Secure on cookies (HTTPS)
	OpenRegistration  bool   // anyone may register; otherwise only the first user
	// SSO login; nil when not configured. When set, it replaces passwords
	// and the provider's groups decide who may sign in, and as what.
	OIDC           *oidc.Client
	OIDCAdminGroup string
	OIDCUserGroup  string
}

type Handler struct {
	db      *database.DB
	cfg     Config
	covers  *covers.Store
	fetcher []Fetcher
	// coverFinder fills in covers the fetchers lack; nil disables it.
	coverFinder CoverFinder
	imports     importJobs
}

func NewHandler(db *database.DB, cfg Config) (*Handler, error) {
	store, err := covers.New(cfg.CoversDir)
	if err != nil {
		return nil, err
	}
	// Trust order: autofill merges answers for the same edition taking each
	// field from the earliest source that has it.
	fetchers := []Fetcher{bibliotekanarodowa.NewFetcher(), lubimyczytac.NewFetcher()}
	if cfg.HardcoverAPIKey != "" {
		fetchers = append(fetchers, hardcover.NewFetcher(cfg.HardcoverAPIKey))
	}
	fetchers = append(fetchers, googlebooks.NewFetcher(cfg.GoogleBooksAPIKey), openlibrary.NewFetcher())
	h := &Handler{
		db:          db,
		cfg:         cfg,
		covers:      store,
		fetcher:     fetchers,
		coverFinder: amazon.NewCovers(),
	}
	h.sweepCovers(context.Background())
	return h, nil
}

// Render renders a component with the CSRF token available to templates.
func Render(c *echo.Context, component templ.Component) error {
	token, _ := c.Get("csrf").(string)
	ctx := layout.WithUser(layout.WithCSRF(c.Request().Context(), token), currentUser(c))
	return component.Render(ctx, c.Response())
}

// Lang picks the language for the request's text. A user setting will take
// precedence over the browser's once there is more than one language.
func Lang(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		r := c.Request()
		c.SetRequest(r.WithContext(i18n.WithLang(r.Context(), i18n.Match(r.Header.Get("Accept-Language")))))
		return next(c)
	}
}

// Toast shows a success message via the "toast" HX-Trigger event.
func Toast(c *echo.Context, msg string) {
	c.Response().Header().Set("HX-Trigger", string(must(json.Marshal(map[string]string{"toast": msg}))))
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// HxRedirect makes htmx navigate to path.
func HxRedirect(c *echo.Context, path string) error {
	c.Response().Header().Set("HX-Redirect", path)
	return c.NoContent(http.StatusOK)
}

// WithID adapts a handler taking the numeric :id path parameter (400 if bad).
func WithID(f func(*echo.Context, int64) error) echo.HandlerFunc {
	return func(c *echo.Context) error {
		id, err := strconv.ParseInt(c.Param("id"), 10, 64)
		if err != nil || id <= 0 {
			return echo.NewHTTPError(http.StatusBadRequest, "Invalid id")
		}
		return f(c, id)
	}
}

func bind(c *echo.Context, v any) error {
	if c.Bind(v) != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "Invalid form data")
	}
	return nil
}

// statusText is http.StatusText in sentence case ("Not found"), matching
// the app's own messages.
func statusText(code int) string {
	s := http.StatusText(code)
	if len(s) < 2 {
		return s
	}
	return s[:1] + strings.ToLower(s[1:])
}

// ErrorHandler maps errors to responses: sql.ErrNoRows is 404, echo.HTTPError
// keeps its code and message, anything else is a logged 500 with no details.
// htmx requests get the plain message; page loads get an error page.
func ErrorHandler(c *echo.Context, err error) {
	if r, _ := echo.UnwrapResponse(c.Response()); r != nil && r.Committed {
		return
	}
	code, msg := http.StatusInternalServerError, "Something went wrong"
	var he *echo.HTTPError
	switch {
	case errors.As(err, &he):
		code, msg = he.Code, cmp.Or(he.Message, statusText(he.Code))
	case errors.Is(err, sql.ErrNoRows):
		code, msg = http.StatusNotFound, "Not found"
	case echo.StatusCode(err) != 0: // echo's sentinel errors (ErrNotFound, CSRF, rate limit, ...)
		code = echo.StatusCode(err)
		msg = statusText(code)
	}
	if c.Request().Method == http.MethodHead {
		err = c.NoContent(code)
	} else if isHX(c) {
		err = c.String(code, msg)
	} else {
		c.Response().WriteHeader(code)
		err = Render(c, layout.Error(code, msg))
	}
	if err != nil {
		c.Logger().Error("error handler failed", "error", err)
	}
}
