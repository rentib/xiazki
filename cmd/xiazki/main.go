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

	"github.com/gorilla/sessions"
	"github.com/joho/godotenv"
	"github.com/labstack/echo-contrib/session"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

func main() {
	if os.Getenv("APP_ENV") != "prod" {
		if err := godotenv.Load(); err != nil {
			log.Printf("Warning: .env file not found: %v", err)
		}
	}

	database, err := database.InitDB("xiazki.db")
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = database.Close() }()

	h := handler.NewHandler(database, os.Getenv("GOOGLE_BOOKS_API_KEY"))
	e := echo.New()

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
		ContentSecurityPolicy: "default-src 'self'; img-src 'self' https: data:; script-src 'self' 'unsafe-inline' 'unsafe-eval'; style-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'",
	}))
	e.Use(middleware.CSRFWithConfig(middleware.CSRFConfig{
		TokenLookup:    "header:X-CSRF-Token",
		CookiePath:     "/",
		CookieHTTPOnly: true,
		CookieSecure:   os.Getenv("APP_ENV") == "prod",
	}))
	sessionSecret := os.Getenv("SESSION_SECRET")
	if sessionSecret == "" {
		log.Fatal("SESSION_SECRET environment variable is required")
	}
	e.Use(session.Middleware(sessions.NewCookieStore([]byte(sessionSecret))))

	e.Static("/static", "web/static")
	e.File("/static/img/cover.jpeg", "assets/img/cover.jpeg")

	e.GET("/login", h.GetLogin)
	e.POST("/login", h.PostLogin)
	e.GET("/register", h.GetRegister)
	e.POST("/register", h.PostRegister)

	protected := e.Group("")
	protected.Use(h.RequireAuth)
	protected.GET("/", h.GetBooks)
	protected.GET("/books", h.GetBooks)
	protected.GET("/person/:id", h.GetPerson)
	protected.GET("/add_book", h.GetAddBook)
	protected.GET("/book/:id", h.GetBook)
	protected.GET("/book/:id/opinions", h.GetBookOpinions)
	protected.GET("/book/:id/edit", h.GetBookEdit)
	protected.GET("/profile", h.GetProfile)

	protectedHX := protected.Group("")
	protectedHX.Use(h.RequireAuthHTMX)
	protectedHX.POST("/logout", h.PostLogout)
	protectedHX.POST("/user/change_password", h.PostUserChangePassword)
	protectedHX.POST("/add_book", h.PostAddBook)
	protectedHX.GET("/add_book/autofill", h.GetAddBookAutofill)
	protected.GET("/add_book/autofill/sse", h.GetAddBookAutofillSSE)
	protectedHX.POST("/add_book/autofill/select", h.PostAddBookAutofillSelect)
	protectedHX.DELETE("/book/:id", h.DeleteBook)
	protectedHX.GET("/book/:id/stats", h.GetBookStats)
	protectedHX.POST("/book/:id/rate", h.PostBookRate)
	protectedHX.POST("/book/:id/review", h.PostBookReview)
	protectedHX.PUT("/book/:id/edit", h.PutBookEdit)
	protectedHX.GET("/book/:id/add_event", h.GetBookAddEvent)
	protectedHX.POST("/book/:id/add_event", h.PostBookAddEvent)
	protectedHX.DELETE("/event/:id", h.DeleteEvent)

	e.Server.ReadHeaderTimeout = 10 * time.Second
	e.Server.ReadTimeout = 30 * time.Second
	e.Server.IdleTimeout = 120 * time.Second
	// No WriteTimeout: it would cut off the autofill SSE stream.

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		if err := e.Start(":8080"); err != nil && !errors.Is(err, http.ErrServerClosed) {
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
