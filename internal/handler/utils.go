package handler

import (
	"context"
	"net/http"

	"xiazki/internal/database"
	"xiazki/internal/model"
	"xiazki/internal/services/googlebooks"
	"xiazki/internal/services/openlibrary"

	"github.com/a-h/templ"
	"github.com/labstack/echo/v4"
)

type Fetcher interface {
	GetISBN(string) (*model.Book, error)
}

type Config struct {
	GoogleBooksAPIKey string
	SecureCookies     bool // set Secure on cookies (HTTPS)
	OpenRegistration  bool // anyone may register; otherwise only the first user
}

type Handler struct {
	db      *database.DB
	cfg     Config
	fetcher []Fetcher
}

func NewHandler(db *database.DB, cfg Config) *Handler {
	return &Handler{
		db:  db,
		cfg: cfg,
		fetcher: []Fetcher{
			googlebooks.NewFetcher(cfg.GoogleBooksAPIKey),
			openlibrary.NewFetcher(),
		},
	}
}

func Render(c echo.Context, component templ.Component) error {
	csrf := c.Get("csrf")
	ctx := context.WithValue(c.Request().Context(), "X-CSRF-Token", csrf)
	return component.Render(ctx, c.Response())
}

func HxRedirect(c echo.Context, path string) error {
	c.Response().Header().Set("HX-Redirect", path)
	return c.NoContent(http.StatusOK)
}
