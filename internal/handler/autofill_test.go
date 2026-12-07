package handler

import (
	"context"
	"sync/atomic"
	"testing"

	"xiazki/internal/model"
)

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
