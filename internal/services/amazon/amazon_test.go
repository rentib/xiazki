package amazon

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/gif"
	"image/jpeg"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"xiazki/internal/services/httpjson"
)

func encode(t *testing.T, w, h int, asGIF bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, w, h))
	var err error
	if asGIF {
		err = gif.Encode(&buf, img, nil)
	} else {
		err = jpeg.Encode(&buf, img, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCoverURL(t *testing.T) {
	images := map[string][]byte{
		"/images/P/0441172717.01.LZZZZZZZ.jpg": encode(t, 330, 500, false), // Dune
		"/images/P/0306406152.01.LZZZZZZZ.jpg": encode(t, 1, 1, true),      // placeholder
	}
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		body, ok := images[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(srv.Close)
	c := &Covers{BaseURL: srv.URL}
	ctx := context.Background()

	u, err := c.CoverURL(ctx, "9780441172719")
	if err != nil || !strings.HasSuffix(u, "/images/P/0441172717.01.LZZZZZZZ.jpg") {
		t.Errorf("cover = %q, %v", u, err)
	}
	for _, isbn := range []string{"9780306406157", "9780765326355"} { // placeholder, 404
		if u, err := c.CoverURL(ctx, isbn); !errors.Is(err, httpjson.ErrNotFound) {
			t.Errorf("%s: got %q, %v; want ErrNotFound", isbn, u, err)
		}
	}
	before := requests
	if _, err := c.CoverURL(ctx, "9791032305690"); !errors.Is(err, httpjson.ErrNotFound) || requests != before {
		t.Errorf("979 ISBN: err = %v, requests %d → %d", err, before, requests)
	}
}
