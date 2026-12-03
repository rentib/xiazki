// Package amazon finds book covers on Amazon's image CDN, which serves a
// product's front cover by ASIN; for books the ASIN is usually the ISBN-10.
// It is not an official API: a missing cover comes back as a 1×1 GIF.
package amazon

import (
	"context"
	"fmt"
	"image"
	_ "image/gif" // register decoders for image.DecodeConfig
	_ "image/jpeg"
	"io"
	"net/http"

	"xiazki/internal/services/httpjson"
	"xiazki/internal/utils"
)

// minSide is the smallest width and height taken as a real cover.
const minSide = 10

type Covers struct {
	BaseURL string
}

func NewCovers() *Covers {
	return &Covers{BaseURL: "https://images-na.ssl-images-amazon.com"}
}

// CoverURL returns the cover image URL for a (normalized, valid) ISBN, or
// httpjson.ErrNotFound when Amazon has no cover or the ISBN has no ISBN-10.
func (c *Covers) CoverURL(ctx context.Context, isbn string) (string, error) {
	isbn10, _ := utils.ISBNPair(isbn)
	if isbn10 == "" {
		return "", httpjson.ErrNotFound
	}
	u := c.BaseURL + "/images/P/" + isbn10 + ".01.LZZZZZZZ.jpg"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "xiazki/1.0 (self-hosted book tracker)")
	resp, err := httpjson.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", httpjson.ErrNotFound
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("GET %s: %s", u, resp.Status)
	}
	cfg, _, err := image.DecodeConfig(io.LimitReader(resp.Body, 1<<20))
	if err != nil || cfg.Width <= minSide || cfg.Height <= minSide {
		return "", httpjson.ErrNotFound
	}
	return u, nil
}
