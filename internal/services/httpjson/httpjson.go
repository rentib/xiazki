// Package httpjson fetches JSON from third-party book APIs; Fetch is the
// shared request path other scrapers build on.
package httpjson

import (
	"bytes"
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

// UserAgent identifies xiazki to APIs that ask clients to say who they are.
const UserAgent = "xiazki/1.0 (self-hosted book tracker)"

// Client is shared by the fetchers; per-request deadlines come from ctx.
var Client = &http.Client{Timeout: 15 * time.Second}

// Get fetches url and decodes its JSON body into v. A 404 is ErrNotFound.
// Network errors and 5xx responses are retried once.
func Get(ctx context.Context, url string, v any) error {
	return do(ctx, v, func() (*http.Request, error) {
		return http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	}, nil)
}

// Post sends body as JSON to url and decodes the JSON reply into v, with
// Get's error handling. header is added to the request (e.g. auth); its
// values never appear in errors.
func Post(ctx context.Context, url string, header http.Header, body, v any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return do(ctx, v, func() (*http.Request, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
		}
		return req, err
	}, header)
}

func do(ctx context.Context, v any, newReq func() (*http.Request, error), header http.Header) error {
	body, err := Fetch(ctx, func() (*http.Request, error) {
		req, err := newReq()
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("User-Agent", UserAgent)
		for k, vs := range header {
			req.Header[k] = vs
		}
		return req, nil
	})
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("decode JSON: %w", err)
	}
	return nil
}

// StatusError is a non-200, non-404 response.
type StatusError struct {
	Method, URL string // URL without its query string
	Code        int
}

func (e StatusError) Error() string {
	return fmt.Sprintf("%s %s: %d %s", e.Method, e.URL, e.Code, http.StatusText(e.Code))
}

// Fetch sends the request newReq builds (it is called again for the retry)
// and returns the body, read up to 4 MiB. A 404 is ErrNotFound; other
// non-200 statuses are StatusError. Network errors and 5xx responses are
// retried once.
func Fetch(ctx context.Context, newReq func() (*http.Request, error)) ([]byte, error) {
	body, err := fetch(newReq)
	var se StatusError
	if err == nil || errors.Is(err, ErrNotFound) || ctx.Err() != nil || (errors.As(err, &se) && se.Code < 500) {
		return body, err
	}
	select {
	case <-time.After(500 * time.Millisecond):
	case <-ctx.Done():
		return nil, err
	}
	return fetch(newReq)
}

func fetch(newReq func() (*http.Request, error)) ([]byte, error) {
	req, err := newReq()
	if err != nil {
		return nil, err
	}
	resp, err := Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", req.Method, safeURL(req), errors.Unwrap(err)) // *url.Error would print the key
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return nil, StatusError{req.Method, safeURL(req), resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", req.Method, safeURL(req), err)
	}
	return body, nil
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
