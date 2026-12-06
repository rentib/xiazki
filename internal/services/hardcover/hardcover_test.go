package hardcover

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
)

// Shaped like the documented schema (docs.hardcover.app, 2026-12).
const editionResp = `{"data": {"editions": [{
  "title": "Dune", "subtitle": null, "isbn_10": "0441172717", "isbn_13": "9780441172719",
  "pages": 896, "release_date": "1990-09-01",
  "publisher": {"name": "Ace"}, "language": {"code2": "en"},
  "image": {"url": "https://assets.hardcover.app/edition/dune.jpg"},
  "contributions": [],
  "book": {
    "title": "Dune", "subtitle": null, "description": " Set on the desert planet Arrakis. ",
    "image": {"url": "https://assets.hardcover.app/book/dune.jpg"},
    "cached_tags": {"Genre": [{"tag": "Science fiction"}, {"tag": "Fiction"}, {"tag": "Classics"}], "Mood": [{"tag": "adventurous"}]},
    "contributions": [
      {"contribution": null, "author": {"name": "Frank Herbert"}},
      {"contribution": "Translator", "author": {"name": "Marek Marszał"}},
      {"contribution": "Illustrator", "author": {"name": "John Schoenherr"}}
    ],
    "featured_book_series": {"position": 1, "series": {"name": "Dune"}}
  }
}]}}`

const searchResp = `{"data": {"search": {"results": {"found": 2, "hits": [
  {"document": {"title": "Dune", "subtitle": "Deluxe Edition", "author_names": ["Frank Herbert"],
    "description": "Arrakis.", "genres": ["Science fiction", "Fiction"], "pages": 658, "release_year": 1965,
    "series_names": ["Dune"], "featured_series_position": 1, "image": {"url": "https://assets.hardcover.app/dune.jpg"},
    "isbns": ["9780441172719", "0441172717"]}},
  {"document": {"title": "Dune Messiah", "author_names": ["Frank Herbert"], "series_names": ["Dune"], "featured_series_position": 2.5}}
]}}}}`

type request struct {
	Query     string         `json:"query"`
	Variables map[string]any `json:"variables"`
}

// serve answers every request with resp and records the requests.
func serve(t *testing.T, status int, resp string, got *[]request, auth *string) *Fetcher {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req request
		_ = json.NewDecoder(r.Body).Decode(&req)
		*got = append(*got, req)
		*auth = r.Header.Get("Authorization")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(resp))
	}))
	t.Cleanup(srv.Close)
	f := NewFetcher("tok")
	f.BaseURL = srv.URL
	return f
}

func TestGetISBN(t *testing.T) {
	var reqs []request
	var auth string
	f := serve(t, http.StatusOK, editionResp, &reqs, &auth)
	b, err := f.GetISBN(context.Background(), "0441172717")
	if err != nil {
		t.Fatal(err)
	}
	if auth != "Bearer tok" {
		t.Errorf("Authorization = %q", auth)
	}
	where, _ := json.Marshal(reqs[0].Variables["where"])
	if !strings.Contains(string(where), `"isbn_13":{"_eq":"9780441172719"}`) || !strings.Contains(string(where), `"isbn_10":{"_eq":"0441172717"}`) {
		t.Errorf("where = %s", where)
	}
	if b.Title != "Dune" || b.ISBN13 != "9780441172719" || b.PageCount != 896 || b.PublishDate != "1990-09-01" ||
		b.Publisher != "Ace" || b.Language != "en" || b.Summary != "Set on the desert planet Arrakis." ||
		b.CoverURL != "https://assets.hardcover.app/edition/dune.jpg" || b.SeriesName != "Dune" || b.SeriesNumber != 1 {
		t.Errorf("book = %+v", b)
	}
	if model.Names(b.Authors) != "Frank Herbert" || model.Names(b.Translators) != "Marek Marszał" || len(b.Narrators) != 0 {
		t.Errorf("credits: %q / %q", model.Names(b.Authors), model.Names(b.Translators))
	}
	if model.Names(b.Tags) != "Science fiction, Fiction, Classics" {
		t.Errorf("tags = %q", model.Names(b.Tags))
	}

	// A 979 ISBN has no ISBN-10 to match on.
	reqs = nil
	_, _ = f.GetISBN(context.Background(), "9791032305690")
	if where, _ := json.Marshal(reqs[0].Variables["where"]); strings.Contains(string(where), "isbn_10") {
		t.Errorf("979 where = %s", where)
	}
}

func TestNotFound(t *testing.T) {
	var reqs []request
	var auth string
	f := serve(t, http.StatusOK, `{"data": {"editions": []}}`, &reqs, &auth)
	if _, err := f.GetISBN(context.Background(), "9780441172719"); !errors.Is(err, httpjson.ErrNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestErrors(t *testing.T) {
	var reqs []request
	var auth string
	f := serve(t, http.StatusOK, `{"errors": [{"message": "field 'x' not found"}]}`, &reqs, &auth)
	if _, err := f.GetISBN(context.Background(), "9780441172719"); err == nil || !strings.Contains(err.Error(), "field 'x' not found") {
		t.Errorf("GraphQL error: %v", err)
	}
	f = serve(t, http.StatusUnauthorized, `{"error": "invalid_token"}`, &reqs, &auth)
	f.token = "Bearer secret-token"
	if _, err := f.GetISBN(context.Background(), "9780441172719"); err == nil || strings.Contains(err.Error(), "secret-token") {
		t.Errorf("401: %v", err)
	}
}

func TestSearch(t *testing.T) {
	var reqs []request
	var auth string
	f := serve(t, http.StatusOK, searchResp, &reqs, &auth)
	books, err := f.Search(context.Background(), "Dune", "Herbert", 8)
	if err != nil {
		t.Fatal(err)
	}
	if reqs[0].Variables["q"] != "Dune Herbert" || reqs[0].Variables["n"] != float64(8) {
		t.Errorf("variables = %v", reqs[0].Variables)
	}
	if len(books) != 2 {
		t.Fatalf("%d books", len(books))
	}
	d := books[0]
	if d.Title != "Dune: Deluxe Edition" || d.PublishDate != "1965" || d.SeriesNumber != 1 || d.ISBN13 != "" ||
		model.Names(d.Authors) != "Frank Herbert" || d.CoverURL == "" {
		t.Errorf("first = %+v", d)
	}
	if m := books[1]; m.SeriesName != "Dune" || m.SeriesNumber != 0 {
		t.Errorf("position 2.5: %+v", m)
	}
}
