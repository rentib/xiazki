package googlebooks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
)

const fixture = `{"items": [
 {"volumeInfo": {"title": "Wrong", "industryIdentifiers": [{"type": "ISBN_13", "identifier": "9999999999999"}]}},
 {"volumeInfo": {
  "title": "Dune", "subtitle": "Deluxe Edition", "authors": ["Frank Herbert"],
  "publishedDate": "2005-08", "description": "<p>Spice &amp; <b>sand</b>.</p>",
  "categories": ["Fiction / Science Fiction / General"], "language": "en", "pageCount": 600,
  "industryIdentifiers": [{"type": "ISBN_10", "identifier": "0441013597"}, {"type": "ISBN_13", "identifier": "9780441013593"}],
  "imageLinks": {"thumbnail": "http://books.google.com/x?id=1&zoom=1&edge=curl"}}}
]}`

func serve(t *testing.T, body string) *Fetcher {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") != "" {
			t.Error("empty API key must not be sent")
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	f := NewFetcher("")
	f.BaseURL = srv.URL
	return f
}

func TestGetISBN(t *testing.T) {
	b, err := serve(t, fixture).GetISBN(context.Background(), "9780441013593")
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string][2]string{
		"title":   {b.Title, "Dune: Deluxe Edition"},
		"summary": {b.Summary, "Spice & sand."},
		"isbn10":  {b.ISBN10, "0441013597"},
		"date":    {b.PublishDate, "2005-08"},
		"cover":   {b.CoverURL, "https://books.google.com/x?id=1&zoom=1"},
		"authors": {model.Names(b.Authors), "Frank Herbert"},
		"tags":    {model.Names(b.Tags), "Fiction, Science Fiction"},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
}

func TestNotFound(t *testing.T) {
	if _, err := serve(t, `{"totalItems": 0}`).GetISBN(context.Background(), "9780441013593"); !errors.Is(err, httpjson.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestErrorHidesAPIKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer srv.Close()
	f := NewFetcher("secret-key")
	f.BaseURL = srv.URL
	_, err := f.GetISBN(context.Background(), "9780441013593")
	if err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("err = %v", err)
	}
	f.BaseURL = "http://127.0.0.1:1" // connection refused
	_, err = f.GetISBN(context.Background(), "9780441013593")
	if err == nil || strings.Contains(err.Error(), "secret-key") {
		t.Fatalf("err = %v", err)
	}
}

func TestSearch(t *testing.T) {
	var q string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q = r.URL.Query().Get("q") + "|" + r.URL.Query().Get("maxResults")
		_, _ = w.Write([]byte(fixture))
	}))
	defer srv.Close()
	f := NewFetcher("")
	f.BaseURL = srv.URL
	bs, err := f.Search(context.Background(), "Ostatnie życzenie", "Sapkowski", 5)
	if err != nil {
		t.Fatal(err)
	}
	if want := `intitle:"Ostatnie życzenie" inauthor:Sapkowski|5`; q != want {
		t.Errorf("q = %q, want %q", q, want)
	}
	if len(bs) != 2 || bs[1].Title != "Dune: Deluxe Edition" || bs[1].ISBN13 != "9780441013593" {
		t.Errorf("got %+v", bs)
	}
}
