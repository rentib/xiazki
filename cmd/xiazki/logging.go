package main

import (
	"log/slog"
	"net/http"
	"os"
	"strings"

	"xiazki/internal/handler"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// newLogger logs JSON in prod (for log collectors) and text otherwise, at
// XIAZKI_LOG_LEVEL (debug, info, warn, error; default info).
func newLogger(prod bool) (*slog.Logger, error) {
	var level slog.Level
	if s := os.Getenv("XIAZKI_LOG_LEVEL"); s != "" {
		if err := level.UnmarshalText([]byte(s)); err != nil {
			return nil, err
		}
	}
	opts := &slog.HandlerOptions{Level: level}
	if prod {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts)), nil
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts)), nil
}

// fatal logs err and exits; log.Fatal would bypass the structured logger.
func fatal(msg string, err error) {
	slog.Error(msg, "error", err)
	os.Exit(1)
}

// requestLogger logs one line per request: static assets at debug, client
// errors at warn, server errors at error.
func requestLogger() echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		LogLatency:  true,
		LogRemoteIP: true,
		LogMethod:   true,
		LogURI:      true,
		LogStatus:   true,
		// Run the error handler first so the logged status is the one sent
		// (e.g. 404 for sql.ErrNoRows, not 500).
		HandleError: true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			level := slog.LevelInfo
			switch {
			case v.Status >= http.StatusInternalServerError:
				level = slog.LevelError
			case v.Status >= http.StatusBadRequest:
				level = slog.LevelWarn
			case strings.HasPrefix(v.URI, "/static/") || strings.HasPrefix(v.URI, "/covers/"):
				level = slog.LevelDebug
			}
			attrs := []slog.Attr{
				slog.String("method", v.Method),
				slog.String("uri", v.URI),
				slog.Int("status", v.Status),
				slog.Duration("latency", v.Latency),
				slog.String("ip", v.RemoteIP),
			}
			if u := handler.Username(c); u != "" {
				attrs = append(attrs, slog.String("user", u))
			}
			if v.Error != nil {
				attrs = append(attrs, slog.String("error", v.Error.Error()))
			}
			c.Logger().LogAttrs(c.Request().Context(), level, "request", attrs...)
			return nil
		},
	})
}
