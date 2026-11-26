package openlibrary

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
)

var fixtures = map[string]string{
	"/isbn/9780441013593.json": `{"title": "Dune", "publish_date": "Aug 2, 2005", "publishers": ["Ace"],
		"isbn_13": ["9780441013593"], "languages": [{"key": "/languages/eng"}],
		"covers": [-1, 42], "works": [{"key": "/works/W1"}]}`,
	"/works/W1.json": `{"description": {"type": "/type/text", "value": "Spice."},
		"subjects": ["Science fiction", "nyt:best", "Herbert, Frank", "Deserts"],
		"authors": [{"author": {"key": "/authors/A1"}}, {"author": {"key": "/authors/BROKEN"}}]}`,
	"/authors/A1.json": `{"name": "Frank Herbert"}`,
}

func serve(t *testing.T) *Fetcher {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := fixtures[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &Fetcher{BaseURL: srv.URL}
}

func TestGetISBN(t *testing.T) {
	b, err := serve(t).GetISBN(context.Background(), "9780441013593")
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string][2]string{
		"summary":  {b.Summary, "Spice."},
		"date":     {b.PublishDate, "2005-08-02"},
		"language": {b.Language, "en"},
		"cover":    {b.CoverURL, "https://covers.openlibrary.org/b/id/42-L.jpg"},
		"authors":  {model.Names(b.Authors), "Frank Herbert"}, // broken author skipped
		"tags":     {model.Names(b.Tags), "Science fiction, Deserts"},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
	if b.Authors[0].OLKey != "A1" {
		t.Errorf("OLKey = %q", b.Authors[0].OLKey)
	}
}

func TestNotFound(t *testing.T) {
	if _, err := serve(t).GetISBN(context.Background(), "0000000000"); !errors.Is(err, httpjson.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}
