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
	"/search.json": `{"docs": [{"title": "Dune", "subtitle": "Deluxe", "author_name": ["Frank Herbert"],
		"cover_i": 7, "subject": ["Science fiction", "nyt:x"],
		"editions": {"docs": [{"key": "/books/OL1M", "title": "Dune", "isbn": ["9780441013593", "0441013597"],
			"publisher": ["Ace"], "publish_date": ["Aug 2, 2005"], "language": ["eng"], "cover_i": 8}]}},
		{"title": "Dune Messiah", "editions": {"docs": []}}]}`,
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
}

func TestNotFound(t *testing.T) {
	if _, err := serve(t).GetISBN(context.Background(), "0000000000"); !errors.Is(err, httpjson.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestSearch(t *testing.T) {
	bs, err := serve(t).Search(context.Background(), "Dune", "Herbert", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(bs) != 2 {
		t.Fatalf("got %d results", len(bs))
	}
	b := bs[0]
	checks := map[string][2]string{
		"title":     {b.Title, "Dune"}, // the edition's, not the work's
		"authors":   {model.Names(b.Authors), "Frank Herbert"},
		"cover":     {b.CoverURL, "https://covers.openlibrary.org/b/id/8-L.jpg"},
		"tags":      {model.Names(b.Tags), "Science fiction"},
		"isbn13":    {b.ISBN13, "9780441013593"},
		"isbn10":    {b.ISBN10, "0441013597"},
		"publisher": {b.Publisher, "Ace"},
		"date":      {b.PublishDate, "2005-08-02"},
		"language":  {b.Language, "en"},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
	if bs[1].ISBN13 != "" || bs[1].Title != "Dune Messiah" {
		t.Errorf("work without edition: %+v", bs[1])
	}
	if bs[1].CoverURL != "" {
		t.Errorf("missing cover_i gave %q", bs[1].CoverURL)
	}
}
