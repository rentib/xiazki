package bibliotekanarodowa

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
)

// Trimmed real records: a translated novel, a newer reprint of another
// translation, an audiobook, and records that must be skipped.
const (
	loz = `{"kind": "książka", "publicationYear": "1997", "marc": {"fields": [
		{"008": "980101s1997    pl           |000 f pol  "},
		{"020": {"ind1": " ", "ind2": " ", "subfields": [{"a": "8371502117"}]}},
		{"020": {"ind1": " ", "ind2": " ", "subfields": [{"z": "9999999999"}]}},
		{"041": {"ind1": "1", "ind2": " ", "subfields": [{"a": "pol"}, {"h": "eng"}]}},
		{"100": {"ind1": "1", "ind2": " ", "subfields": [{"a": "Herbert, Frank"}, {"d": "(1920-1986)"}]}},
		{"245": {"ind1": "1", "ind2": "0", "subfields": [{"a": "Diuna /"}, {"c": "Frank Herbert ; przeł. Jerzy Łoziński."}]}},
		{"260": {"ind1": " ", "ind2": " ", "subfields": [{"a": "Poznań :"}, {"b": "Zysk i S-ka,"}, {"c": "cop. 1997"}]}},
		{"300": {"ind1": " ", "ind2": " ", "subfields": [{"a": "572, [3] s. :"}]}},
		{"490": {"ind1": "0", "ind2": " ", "subfields": [{"a": "Fantastyka"}]}},
		{"490": {"ind1": "0", "ind2": " ", "subfields": [{"a": "Kroniki Diuny / Frank Herbert ;"}, {"v": "t. 1"}]}},
		{"655": {"ind1": " ", "ind2": "7", "subfields": [{"a": "Science fiction"}]}},
		{"700": {"ind1": "1", "ind2": " ", "subfields": [{"a": "Łoziński, Jerzy"}, {"d": "(1947- )"}, {"e": "Tłumaczenie"}]}},
		{"700": {"ind1": "1", "ind2": " ", "subfields": [{"a": "Herbert, Frank"}, {"t": "Dune"}]}},
		{"700": {"ind1": "1", "ind2": " ", "subfields": [{"a": "Anderson, Kevin J."}, {"e": "Autor"}]}}
	]}}`
	marszal = `{"kind": "książka", "publicationYear": "2024", "marc": {"fields": [
		{"020": {"ind1": " ", "ind2": " ", "subfields": [{"a": "9788383381602"}]}},
		{"041": {"ind1": " ", "ind2": " ", "subfields": [{"a": "pol"}]}},
		{"245": {"ind1": "1", "ind2": "0", "subfields": [{"a": "Diuna /"}]}},
		{"264": {"ind1": " ", "ind2": "1", "subfields": [{"b": "Rebis,"}, {"c": "2024."}]}},
		{"264": {"ind1": " ", "ind2": "4", "subfields": [{"c": "©2023"}]}},
		{"700": {"ind1": "1", "ind2": " ", "subfields": [{"a": "Marszał, Marek"}, {"e": "Tłumaczenie"}]}}
	]}}`
	marszalOld = `{"kind": "książka", "publicationYear": "2021", "marc": {"fields": [
		{"041": {"ind1": " ", "ind2": " ", "subfields": [{"a": "pol"}]}},
		{"245": {"ind1": "1", "ind2": "0", "subfields": [{"a": "Diuna /"}]}},
		{"700": {"ind1": "1", "ind2": " ", "subfields": [{"a": "Marszał, Marek"}, {"e": "Tłumaczenie"}]}}
	]}}`
	sequel = `{"kind": "książka", "publicationYear": "2025", "marc": {"fields": [
		{"041": {"ind1": " ", "ind2": " ", "subfields": [{"a": "pol"}]}},
		{"245": {"ind1": "1", "ind2": "0", "subfields": [{"a": "Diuna :"}, {"b": "ród Corrinów /"}]}}
	]}}`
	czech = `{"kind": "książka", "publicationYear": "2026", "marc": {"fields": [
		{"041": {"ind1": " ", "ind2": " ", "subfields": [{"a": "cze"}]}},
		{"245": {"ind1": "1", "ind2": "0", "subfields": [{"a": "Diuna /"}]}}
	]}}`
	audiobook = `{"kind": "audiobook", "publicationYear": "2011", "marc": {"fields": [
		{"041": {"ind1": " ", "ind2": " ", "subfields": [{"a": "pol"}]}},
		{"245": {"ind1": "1", "ind2": "0", "subfields": [{"a": "Ostatnie życzenie."}, {"n": "Cz. 1 /"}]}},
		{"300": {"ind1": " ", "ind2": " ", "subfields": [{"a": "1 CD (5 godz. 1 min) :"}]}},
		{"700": {"ind1": "1", "ind2": " ", "subfields": [{"a": "Banaszyk, Krzysztof"}, {"e": "Wykonanie"}]}}
	]}}`
	film    = `{"kind": "film", "marc": {"fields": [{"245": {"subfields": [{"a": "Diuna"}]}}]}}`
	deleted = `{"kind": "książka", "deleted": true, "marc": {"fields": [{"245": {"subfields": [{"a": "Diuna"}]}}]}}`
)

func serve(t *testing.T) (*Fetcher, *[]string) {
	var queries []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		queries = append(queries, r.URL.RawQuery)
		body := `{"bibs": []}`
		switch {
		case q.Get("isbnIssn") == "8371502117":
			body = `{"bibs": [` + marszal + `,` + loz + `]}`
		case q.Get("title") == "Diuna":
			body = `{"bibs": [` + film + `,` + loz + `,` + czech + `,` + marszalOld + `,` + sequel + `,` + marszal + `,` + deleted + `]}`
		case q.Get("author") == "Sapkowski":
			body = `{"bibs": [` + audiobook + `]}`
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return &Fetcher{BaseURL: srv.URL}, &queries
}

func check(t *testing.T, got map[string][2]string) {
	t.Helper()
	for name, c := range got {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
}

func TestGetISBN(t *testing.T) {
	f, _ := serve(t)
	b, err := f.GetISBN(context.Background(), "8371502117")
	if err != nil {
		t.Fatal(err)
	}
	check(t, map[string][2]string{
		"title":       {b.Title, "Diuna"},
		"authors":     {model.Names(b.Authors), "Frank Herbert, Kevin J. Anderson"},
		"translators": {model.Names(b.Translators), "Jerzy Łoziński"},
		"publisher":   {b.Publisher, "Zysk i S-ka"},
		"date":        {b.PublishDate, "1997"},
		"pages":       {strconv.FormatInt(b.PageCount, 10), "572"},
		"language":    {b.Language, "pl"},
		"isbn10":      {b.ISBN10, "8371502117"},
		"isbn13":      {b.ISBN13, ""},
		"series":      {b.SeriesName + " #" + strconv.FormatInt(b.SeriesNumber, 10), "Kroniki Diuny #1"},
		"tags":        {model.Names(b.Tags), "Science fiction"},
	})
}

func TestGetISBNNotFound(t *testing.T) {
	f, _ := serve(t)
	if _, err := f.GetISBN(context.Background(), "0000000000"); !errors.Is(err, httpjson.ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestSearchRanking(t *testing.T) {
	f, queries := serve(t)
	bs, err := f.Search(context.Background(), "Diuna", "", 10)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, b := range bs {
		got = append(got, b.Title+"/"+b.PublishDate+"/"+model.Names(b.Translators))
	}
	// Polish exact matches first, one per translation (newest), then the
	// reprint, then the sequel; foreign editions last; film and deleted
	// records dropped.
	want := []string{"Diuna/2024/Marek Marszał", "Diuna/1997/Jerzy Łoziński", "Diuna/2021/Marek Marszał", "Diuna: ród Corrinów/2025/", "Diuna/2026/"}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %q, want %q", got, want)
		}
	}
	if q := (*queries)[0]; q != "limit=100&title=Diuna" {
		t.Errorf("query = %q", q)
	}

	bs, _ = f.Search(context.Background(), "Diuna", "", 2)
	if len(bs) != 2 {
		t.Errorf("limit not applied: %d results", len(bs))
	}
}

func TestSearchAudiobook(t *testing.T) {
	f, _ := serve(t)
	bs, err := f.Search(context.Background(), "", "Sapkowski", 5)
	if err != nil || len(bs) != 1 {
		t.Fatalf("got %v, %v", bs, err)
	}
	check(t, map[string][2]string{
		"title":     {bs[0].Title, "Ostatnie życzenie. Cz. 1"},
		"narrators": {model.Names(bs[0].Narrators), "Krzysztof Banaszyk"},
		"pages":     {strconv.FormatInt(bs[0].PageCount, 10), "0"},
	})
}
