// Package httpjson fetches JSON from third-party book APIs.
package httpjson

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// ErrNotFound means the remote has no record for the request.
var ErrNotFound = errors.New("not found")

const maxBody = 4 << 20

// Client is shared by the fetchers; per-request deadlines come from ctx.
var Client = &http.Client{Timeout: 15 * time.Second}

// Get fetches url and decodes its JSON body into v. A 404 is ErrNotFound.
// Network errors and 5xx responses are retried once.
func Get(ctx context.Context, url string, v any) error {
	err := get(ctx, url, v)
	var se statusError
	if err == nil || errors.Is(err, ErrNotFound) || ctx.Err() != nil || (errors.As(err, &se) && se.code < 500) {
		return err
	}
	select {
	case <-time.After(500 * time.Millisecond):
	case <-ctx.Done():
		return err
	}
	return get(ctx, url, v)
}

type statusError struct {
	url  string
	code int
}

func (e statusError) Error() string {
	return fmt.Sprintf("GET %s: %d %s", e.url, e.code, http.StatusText(e.code))
}

func get(ctx context.Context, url string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "xiazki/1.0 (self-hosted book tracker)")
	resp, err := Client.Do(req)
	if err != nil {
		return fmt.Errorf("GET %s: %w", safeURL(req), errors.Unwrap(err)) // *url.Error would print the key
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return statusError{safeURL(req), resp.StatusCode}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(v); err != nil {
		return fmt.Errorf("GET %s: decode: %w", safeURL(req), err)
	}
	return nil
}

// First returns the first element of s, or the zero value.
func First[T any](s []T) T {
	var zero T
	if len(s) == 0 {
		return zero
	}
	return s[0]
}

// safeURL drops the query string, which may hold an API key.
func safeURL(req *http.Request) string { return req.URL.Host + req.URL.Path }
