package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"xiazki/internal/database"
	"xiazki/internal/handler"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"
)

func main() {
	if os.Getenv("APP_ENV") != "prod" {
		if err := godotenv.Load(); err != nil {
			log.Printf("Warning: .env file not found: %v", err)
		}
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "xiazki.db"
	}
	database, err := database.InitDB(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = database.Close() }()

	prod := os.Getenv("APP_ENV") == "prod"
	coversDir := os.Getenv("COVERS_DIR")
	if coversDir == "" {
		coversDir = "covers"
	}
	h, err := handler.NewHandler(database, handler.Config{
		CoversDir:         coversDir,
		GoogleBooksAPIKey: os.Getenv("GOOGLE_BOOKS_API_KEY"),
		SecureCookies:     prod,
		OpenRegistration:  os.Getenv("REGISTRATION") == "open",
	})
	if err != nil {
		log.Fatal(err)
	}
	e := echo.New()
	e.HTTPErrorHandler = handler.ErrorHandler
	// Trust X-Forwarded-For only from loopback/private proxies.
	e.IPExtractor = echo.ExtractIPFromXFFHeader()

	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogStatus: true,
		LogURI:    true,
		Skipper: func(c echo.Context) bool {
			return c.Request().RequestURI == "/favicon.ico"
		},
		BeforeNextFunc: func(c echo.Context) {},
		LogValuesFunc: func(c echo.Context, v middleware.RequestLoggerValues) error {
			fmt.Printf("[%v %v: %v]\n", c.Request().Method, c.Request().RequestURI, v.Status)
			return nil
		},
	}))
	if os.Getenv("APP_ENV") != "prod" {
		// Never let the browser cache anything in dev, so live reloads
		// always pick up fresh CSS/JS and HTML.
		e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c echo.Context) error {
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
		ContentSecurityPolicy: "default-src 'self'; img-src 'self' https: data:; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'",
	}))
	e.Use(middleware.CSRFWithConfig(middleware.CSRFConfig{
		TokenLookup:    "header:X-CSRF-Token",
		CookiePath:     "/",
		CookieHTTPOnly: true,
		CookieSecure:   prod,
		CookieSameSite: http.SameSiteStrictMode,
	}))
	e.Use(h.LoadUser)

	e.Static("/static", "web/static")
	e.File("/static/img/cover.jpeg", "assets/img/cover.jpeg")

	// ~10 attempts per minute per IP, bursts of 10
	authLimit := middleware.RateLimiter(middleware.NewRateLimiterMemoryStoreWithConfig(
		middleware.RateLimiterMemoryStoreConfig{Rate: rate.Limit(10.0 / 60), Burst: 10, ExpiresIn: 10 * time.Minute},
	))
	// Middleware is attached per route: empty-prefix groups in echo add
	// catch-all routes that would turn unknown URLs into 400/403 instead of 404.
	auth, hx, admin := h.RequireAuth, h.RequireHX, h.RequireAdmin

	e.GET("/login", h.GetLogin)
	e.POST("/login", h.PostLogin, authLimit)
	e.GET("/register", h.GetRegister)
	e.POST("/register", h.PostRegister, authLimit)
	e.POST("/logout", h.PostLogout, auth, hx)

	// full pages
	e.GET("/", h.GetBooks, auth)
	e.GET("/books", h.GetBooks, auth)
	e.GET("/book/:id", h.GetBook, auth)
	e.GET("/book/:id/opinions", h.GetBookOpinions, auth)
	e.GET("/book/:id/edit", h.GetBookEdit, auth)
	e.GET("/add_book", h.GetAddBook, auth)
	e.GET("/person/:id", h.GetPerson, auth)
	e.GET("/profile", h.GetProfile, auth)
	e.GET("/admin", h.GetAdmin, auth, admin)
	e.GET("/covers/:name", h.GetCover, auth)
	e.GET("/add_book/autofill/sse", h.GetAddBookAutofillSSE, auth) // EventSource can't set headers

	// htmx fragments and mutations
	e.GET("/add_book/autofill", h.GetAddBookAutofill, auth, hx)
	upload := middleware.BodyLimit("12M") // cover images are capped at 10 MB
	e.POST("/add_book", h.PostAddBook, auth, hx, upload)
	e.PUT("/book/:id/edit", h.PutBookEdit, auth, hx, upload)
	e.DELETE("/book/:id", h.DeleteBook, auth, hx, admin)
	e.GET("/book/:id/stats", h.GetBookStats, auth, hx)
	e.POST("/book/:id/rate", h.PostBookRate, auth, hx)
	e.POST("/book/:id/review", h.PostBookReview, auth, hx)
	e.GET("/book/:id/add_event", h.GetBookAddEvent, auth, hx)
	e.POST("/book/:id/add_event", h.PostBookAddEvent, auth, hx)
	e.DELETE("/event/:id", h.DeleteEvent, auth, hx)
	e.POST("/book/:id/to_read", h.PostBookToRead, auth, hx)
	e.DELETE("/book/:id/to_read", h.DeleteBookToRead, auth, hx)
	e.POST("/user/change_password", h.PostUserChangePassword, auth, hx)
	e.POST("/user/theme", h.PostUserTheme, auth, hx)
	e.POST("/person/:id/merge", h.PostPersonMerge, auth, hx, admin)
	e.POST("/admin/users", h.PostAdminUser, auth, hx, admin)
	e.POST("/admin/users/:id/disabled", h.PostAdminUserDisabled, auth, hx, admin)

	e.Server.ReadHeaderTimeout = 10 * time.Second
	e.Server.ReadTimeout = 30 * time.Second
	e.Server.IdleTimeout = 120 * time.Second
	// No WriteTimeout: it would cut off the autofill SSE stream.

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		addr := os.Getenv("ADDR")
		if addr == "" {
			addr = ":8080"
		}
		if err := e.Start(addr); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := e.Shutdown(shutdownCtx); err != nil {
		log.Print(err)
	}
}
