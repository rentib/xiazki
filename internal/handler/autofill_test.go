package handler

import (
	"context"
	"net/url"
	"sync/atomic"
	"testing"

	"xiazki/internal/model"
)

func TestParseAutofill(t *testing.T) {
	tests := []struct {
		query          string
		ok             bool
		err, isbn, enc string
	}{
		{query: "", ok: false}, // modal just opened
		{query: "isbn=&title=&author=", ok: false, err: "Enter an ISBN, or a title and/or author"},
		{query: "isbn=123", ok: false, err: "Invalid ISBN format"},
		{query: "isbn=978-0-441-01359-3&title=x", ok: true, isbn: "9780441013593", enc: "isbn=9780441013593"},
		{query: "isbn=&title=+Ostatnie+%C5%BCyczenie+&author=", ok: true, enc: "title=Ostatnie+%C5%BCyczenie"},
		{query: "author=Sapkowski", ok: true, enc: "author=Sapkowski"},
	}
	for _, tt := range tests {
		q, _ := url.ParseQuery(tt.query)
		v, errs, ok := parseAutofill(q)
		if ok != tt.ok || errs["isbn"] != tt.err || v.ISBN != tt.isbn && tt.isbn != "" {
			t.Errorf("%q: ok=%v errs=%v isbn=%q", tt.query, ok, errs, v.ISBN)
		}
		if ok && v.Query() != tt.enc {
			t.Errorf("%q: Query() = %q, want %q", tt.query, v.Query(), tt.enc)
		}
	}
}

func TestFindCovers(t *testing.T) {
	const isbnNoCover = "9780306406157"
	var calls atomic.Int32
	h := &Handler{coverFinder: fakeCoverFinder{covers: map[string]string{isbnDune: "https://amazon/dune.jpg"}, calls: &calls}}
	ed := func(b model.Book) *edition { return &edition{answers: []match{{book: &b}}} }
	dune := ed(model.Book{ISBN13: isbnDune})
	editions := map[string]*edition{
		isbnDune:    dune,
		isbnNoCover: ed(model.Book{ISBN13: isbnNoCover}),
		"covered":   ed(model.Book{ISBN13: "9780765326355", CoverURL: "https://ol/x.jpg"}),
	}
	var got []*edition
	for e := range h.findCovers(context.Background(), editions) {
		got = append(got, e)
	}
	if len(got) != 1 || got[0] != dune || dune.merged().CoverURL != "https://amazon/dune.jpg" {
		t.Errorf("found %d editions, dune cover %q", len(got), dune.merged().CoverURL)
	}
	if n := calls.Load(); n != 2 {
		t.Errorf("finder calls = %d, want 2 (covered edition skipped)", n)
	}
}
