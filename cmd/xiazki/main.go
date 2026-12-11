package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"xiazki/internal/database"
	"xiazki/internal/handler"
	"xiazki/internal/oidc"
	"xiazki/web"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func env(key, def string) string { return cmp.Or(os.Getenv(key), def) }

func main() {
	prod := os.Getenv("XIAZKI_MODE") == "prod"
	var dotenvErr error
	if !prod {
		dotenvErr = godotenv.Load()
	}
	logger, err := newLogger(prod)
	if err != nil {
		fatal("invalid XIAZKI_LOG_LEVEL", err)
	}
	slog.SetDefault(logger)
	if dotenvErr != nil {
		slog.Warn(".env not loaded", "error", dotenvErr)
	}

	dbPath, coversDir := env("XIAZKI_DB_PATH", "xiazki.db"), env("XIAZKI_COVERS_DIR", "covers")
	database, err := database.InitDB(dbPath)
	if err != nil {
		fatal("open database", err)
	}
	defer func() { _ = database.Close() }()

	var sso *oidc.Client
	if issuer := os.Getenv("XIAZKI_OIDC_ISSUER"); issuer != "" {
		sso = oidc.New(oidc.Config{
			Issuer:       issuer,
			ClientID:     os.Getenv("XIAZKI_OIDC_CLIENT_ID"),
			ClientSecret: os.Getenv("XIAZKI_OIDC_CLIENT_SECRET"),
			RedirectURL:  os.Getenv("XIAZKI_OIDC_REDIRECT_URL"),
		})
	}

	h, err := handler.NewHandler(database, handler.Config{
		CoversDir:         coversDir,
		GoogleBooksAPIKey: os.Getenv("XIAZKI_GOOGLE_BOOKS_API_KEY"),
		HardcoverAPIKey:   os.Getenv("XIAZKI_HARDCOVER_API_KEY"),
		SecureCookies:     prod,
		OpenRegistration:  os.Getenv("XIAZKI_REGISTRATION") == "open",
		OIDC:              sso,
		OIDCAdminGroup:    env("XIAZKI_OIDC_ADMIN_GROUP", "admin"),
		OIDCUserGroup:     env("XIAZKI_OIDC_USER_GROUP", "user"),
	})
	if err != nil {
		fatal("init handler", err)
	}

	authMode := "password"
	if sso != nil {
		authMode = "oidc"
	}
	slog.Info("config",
		"mode", env("XIAZKI_MODE", "dev"),
		"db", dbPath,
		"covers", coversDir,
		"auth", authMode,
		"registration", env("XIAZKI_REGISTRATION", "closed"),
		"google_books", os.Getenv("XIAZKI_GOOGLE_BOOKS_API_KEY") != "",
		"hardcover", os.Getenv("XIAZKI_HARDCOVER_API_KEY") != "",
	)

	e := echo.New()
	e.Logger = logger
	e.HTTPErrorHandler = handler.ErrorHandler
	// Trust X-Forwarded-For only from loopback/private proxies.
	e.IPExtractor = echo.ExtractIPFromXFFHeader()

	e.Use(requestLogger())
	e.Use(handler.Lang)
	if !prod {
		// Never let the browser cache anything in dev, so live reloads
		// always pick up fresh CSS/JS and HTML.
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Response().Header().Set("Cache-Control", "no-store")
				return next(c)
			}
		})
	}
	e.Use(middleware.Recover())
	e.Use(middleware.SecureWithConfig(middleware.SecureConfig{
		XSSProtection:         "1; mode=block",
		ContentTypeNosniff:    "nosniff",
		XFrameOptions:         "DENY",
		ReferrerPolicy:        "same-origin",
		ContentSecurityPolicy: "default-src 'self'; img-src 'self' https: data:; script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'",
	}))
	e.Use(middleware.CSRFWithConfig(middleware.CSRFConfig{
		TokenLookup:    "header:X-CSRF-Token",
		CookiePath:     "/",
		CookieHTTPOnly: true,
		CookieSecure:   prod,
		CookieSameSite: http.SameSiteStrictMode,
	}))
	e.Use(h.LoadUser)

	// Static files are embedded; in dev they're read from disk so CSS/JS edits
	// show up without a rebuild.
	if prod {
		// Embedded files have no modtime, so without this nothing is cached.
		e.StaticFS("/static", echo.MustSubFS(web.Static, "static"), func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				c.Response().Header().Set("Cache-Control", "public, max-age=86400")
				return next(c)
			}
		})
	} else {
		e.StaticFS("/static", os.DirFS("web/static"))
	}

	// ~10 attempts per minute per IP, bursts of 10
	authLimit := middleware.RateLimiter(middleware.NewRateLimiterMemoryStoreWithConfig(
		middleware.RateLimiterMemoryStoreConfig{Rate: 10.0 / 60, Burst: 10, ExpiresIn: 10 * time.Minute},
	))
	// Middleware is attached per route: empty-prefix groups in echo add
	// catch-all routes that would turn unknown URLs into 400/403 instead of 404.
	auth, hx, admin, withID := h.RequireAuth, h.RequireHX, h.RequireAdmin, handler.WithID

	e.GET("/login", h.GetLogin)
	e.POST("/logout", h.PostLogout, auth, hx)
	// SSO replaces passwords entirely.
	if sso != nil {
		e.GET("/auth/oidc/login", h.GetOIDCLogin, authLimit)
		e.GET("/auth/oidc/callback", h.GetOIDCCallback, authLimit)
	} else {
		e.POST("/login", h.PostLogin, authLimit)
		e.GET("/register", h.GetRegister)
		e.POST("/register", h.PostRegister, authLimit)
		e.POST("/user/change_password", h.PostUserChangePassword, auth, hx)
		e.POST("/admin/users", h.PostAdminUser, auth, hx, admin)
	}

	// full pages
	e.GET("/", h.GetBooks, auth)
	e.GET("/books", h.GetBooks, auth)
	e.GET("/book/:id", withID(h.GetBook), auth)
	e.GET("/book/:id/reviews", withID(h.GetBookReviews), auth)
	e.GET("/book/:id/edit", withID(h.GetBookEdit), auth)
	e.GET("/add_book", h.GetAddBook, auth)
	e.GET("/person/:id", withID(h.GetPerson), auth)
	e.GET("/publisher/:id", withID(h.GetPublisher), auth)
	e.GET("/series/:id", withID(h.GetSeries), auth)
	e.GET("/stats", h.GetStats, auth)
	e.GET("/profile", h.GetProfile, auth)
	e.GET("/admin", h.GetAdmin, auth, admin)
	e.GET("/covers/:name", h.GetCover, auth)
	e.GET("/add_book/autofill/sse", h.GetAddBookAutofillSSE, auth) // EventSource can't set headers
	e.GET("/profile/import/:token/sse", h.GetProfileImportSSE, auth)
	e.GET("/profile/export", h.GetProfileExport, auth)

	// htmx fragments and mutations
	e.GET("/add_book/autofill", h.GetAddBookAutofill, auth, hx)
	e.GET("/suggest/:field", h.GetSuggest, auth, hx)
	upload := middleware.BodyLimit(12 << 20) // cover images are capped at 10 MB
	e.POST("/add_book", h.PostAddBook, auth, hx, upload)
	e.PUT("/book/:id/edit", withID(h.PutBookEdit), auth, hx, upload)
	e.DELETE("/book/:id", withID(h.DeleteBook), auth, hx, admin)
	e.GET("/book/:id/stats", withID(h.GetBookStats), auth, hx)
	for path, n := range map[string]handler.Named{"/person": handler.Person, "/publisher": handler.Publisher, "/series": handler.Series} {
		e.GET(path+"/:id/rename", withID(h.GetRename(n)), auth, hx)
		e.PUT(path+"/:id/rename", withID(h.PutRename(n)), auth, hx)
	}
	e.POST("/book/:id/rate", withID(h.PostBookRate), auth, hx)
	e.POST("/book/:id/review", withID(h.PostBookReview), auth, hx)
	e.GET("/book/:id/review/delete", withID(h.GetBookReviewDelete), auth, hx)
	e.DELETE("/book/:id/review", withID(h.DeleteBookReview), auth, hx)
	e.GET("/book/:id/add_event", withID(h.GetBookAddEvent), auth, hx)
	e.POST("/book/:id/add_event", withID(h.PostBookAddEvent), auth, hx)
	e.DELETE("/event/:id", withID(h.DeleteEvent), auth, hx)
	e.POST("/book/:id/to_read", withID(h.PostBookToRead), auth, hx)
	e.DELETE("/book/:id/to_read", withID(h.DeleteBookToRead), auth, hx)
	e.POST("/user/theme", h.PostUserTheme, auth, hx)
	e.GET("/profile/import", h.GetProfileImport, auth, hx)
	e.POST("/profile/import", h.PostProfileImport, auth, hx, middleware.BodyLimit(1<<20))
	e.POST("/admin/users/:id/disabled", h.PostAdminUserDisabled, auth, hx, admin)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	sc := echo.StartConfig{
		Address:         ":" + env("XIAZKI_PORT", "8080"),
		HideBanner:      true,
		GracefulTimeout: 10 * time.Second,
		OnShutdownError: func(err error) { slog.Error("shutdown", "error", err) },
		BeforeServeFunc: func(s *http.Server) error {
			s.ReadHeaderTimeout = 10 * time.Second
			s.ReadTimeout = 30 * time.Second
			s.IdleTimeout = 120 * time.Second
			// No WriteTimeout: it would cut off the autofill SSE stream.
			return nil
		},
	}
	if err := sc.Start(ctx, e); err != nil && !errors.Is(err, http.ErrServerClosed) {
		fatal("server", err)
	}
}
