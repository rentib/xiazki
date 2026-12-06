package lubimyczytac

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
	"xiazki/internal/services/scrape"
)

// Trimmed from real pages (2026-12).
const odysejaPage = `<!DOCTYPE html><html><head>
<meta property="books:isbn" content="9788381886161" />
<meta property="books:author" content="Arthur C. Clarke" />
<meta property="og:image" content="https://s.lubimyczytac.pl/upload/books/5051000/5051954/1041834-352x500.jpg" />
</head><body>
<button data-url-param="5051954" data-buybox-url="https://buybox.click/17929/buybox.json?name=Odyseja+kosmiczna+2010&info[]=Arthur+C.+Clarke&number[]=9788381886161&number[]=9788379278930&number[]=8371694261&number[]=9788389640956&skip_jQuery=1" class="price-alert__cta"></button>
<div class="title-container relative"><h1 class="book__title"> Odyseja kosmiczna 2010 </h1></div>
<span class="author pb-2"><a class="author-chip" href="https://lubimyczytac.pl/autor/3265/arthur-c-clarke"><img src="x.jpg" alt="" class="author-chip__avatar" />Arthur C. Clarke</a></span>
<span class="author pb-2 d-lg-none"><a class="author-chip" href="https://lubimyczytac.pl/autor/3265/arthur-c-clarke">Arthur C. Clarke</a></span>
<div><span class="btn btn-link d-lg-none px-0 t-400"><span class="ml-2"><a href="https://lubimyczytac.pl/wydawnictwo/7777/rebis">Rebis</a></span></span></div>
<span class="d-none d-sm-block mt-1"> Cykl:<a href="/cykl/5162/odyseja-kosmiczna"> Odyseja Kosmiczna (tom 2) </a></span>
<div class="collapse" id="book-details"><dl><dt class="d-block d-sm-none"> Kategoria:</dt><dd class="d-block d-sm-none"><a href="/kategoria/beletrystyka/fantasy-science-fiction"> fantasy, science fiction </a></dd><dt> Format:</dt><dd> papier</dd><dt class="d-block d-sm-none"> Cykl:</dt><dd class="d-block d-sm-none"><a href="/cykl/5162/odyseja-kosmiczna"> Odyseja Kosmiczna (tom 2) </a></dd><dt class="d-block d-sm-none"> Seria:</dt><dd class="d-block d-sm-none"><a href="/seria/21288/wehikul-czasu-rebis"> Wehikuł czasu [Rebis] </a></dd><dt> Tytuł oryginału:</dt><dd> 2010: Space Odyssey </dd><dt> Data wydania:</dt><dd> 2023-01-24 </dd><dt title="Data pierwszego wydania polskiego"> Data 1. wyd. pol.:</dt><dd> 1995-01-01 </dd><dt> Liczba stron:</dt><dd> 360 </dd><dt class="d-block d-sm-none"> Czas czytania</dt><dd class="d-block d-sm-none"><span> 6 <span class="time-info-small"> godz.</span></span></dd><dt> Język:</dt><dd> polski </dd><dt> ISBN:</dt><dd> 9788381886161 </dd></dl></div>
<div class="book__description text-collapse pr-0 pl-0 pl-lg-3" id="book-description"> Dziewięć lat po katastrofalnej misji Discovery.<br /><br />Tymczasem istota, która była Davidem Bowmanem, wyrusza na Ziemię. </div>
</body></html>`

const diunaPage = `<html><head><meta property="og:image" content="https://s.lubimyczytac.pl/upload/books/4942000/4942534/1177545-352x500.jpg" /></head><body>
<h1 class="book__title"> Diuna </h1>
<span class="author pb-2"><a class="author-chip" href="https://lubimyczytac.pl/autor/3481/frank-herbert">Frank Herbert</a></span>
<span class="book__txt"> Wydawnictwo: <a href="https://lubimyczytac.pl/wydawnictwo/7777/rebis">Rebis</a></span>
<div class="collapse" id="book-details"><dl><dt> Kategoria:</dt><dd><a href="/kategoria/x"> fantasy, science fiction </a></dd><dt> Cykl:</dt><dd><a href="/cykl/1/kroniki-diuny"> Kroniki Diuny (tom 1) </a></dd><dt> Data wydania:</dt><dd> 2024-01-01 </dd><dt> Liczba stron:</dt><dd> 777 </dd><dt> Język:</dt><dd> polski </dd><dt> ISBN:</dt><dd> 9788381884105 </dd><dt> Tłumacz:</dt><dd><a href="https://lubimyczytac.pl/tlumacz/11946/marek-marszal">Marek Marszał</a></dd></dl></div>
<div id="book-description">"Diuna" otrzymała dwie nagrody.</div>
</body></html>`

// searchCard renders one result as the search endpoint does.
func searchCard(path, title string) string {
	return `<div class="book-card book-card--l" data-book-id="1"><div class="book-card__primary"><div class="book-card__info-box">
<a class="book-card__title" title="` + title + `" href="` + path + `"> ` + title + ` </a>
<div class="book-card__author"><a href="https://lubimyczytac.pl/autor/1/x">X</a></div></div></div></div>`
}

// serve answers searches with results (book page paths and titles), and the
// paths with pages; it records the search phrases.
func serve(t *testing.T, results [][2]string, pages map[string]string, phrases *[]string) *Fetcher {
	t.Helper()
	scrape.Gap = 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/searcher/getNextResults/ksiazki" {
			if r.Method != http.MethodPost {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			*phrases = append(*phrases, r.FormValue("phrase"))
			var content strings.Builder
			for _, res := range results {
				content.WriteString(searchCard(res[0], res[1]))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"code": "OK", "data": map[string]string{"content": content.String()}})
			return
		}
		page, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(page))
	}))
	t.Cleanup(srv.Close)
	f := NewFetcher()
	f.BaseURL = srv.URL
	return f
}

var pages = map[string]string{
	"/ksiazka/5051954/odyseja-kosmiczna-2010": odysejaPage,
	"/ksiazka/4942534/diuna":                  diunaPage,
}

func TestIdentify(t *testing.T) {
	var phrases []string
	results := [][2]string{
		{"/ksiazka/4942534/diuna", "Diuna"},
		{"https://lubimyczytac.pl/ksiazka/5051954/odyseja-kosmiczna-2010", "Odyseja kosmiczna 2010"},
	}
	f := serve(t, results, pages, &phrases)
	ctx := context.Background()

	b, err := f.Identify(ctx, "9788381886161", "2010: Odyseja kosmiczna", "Arthur C. Clarke")
	if err != nil {
		t.Fatal(err)
	}
	want := model.Book{
		Title: "Odyseja kosmiczna 2010", ISBN10: "8381886163", ISBN13: "9788381886161",
		Language: "pl", Publisher: "Rebis", PublishDate: "2023-01-24", PageCount: 360,
		SeriesName: "Odyseja Kosmiczna", SeriesNumber: 2,
		CoverURL: "https://s.lubimyczytac.pl/upload/books/5051000/5051954/1041834-352x500.jpg",
		Summary:  "Dziewięć lat po katastrofalnej misji Discovery.\nTymczasem istota, która była Davidem Bowmanem, wyrusza na Ziemię.",
	}
	got := *b
	got.Authors, got.Translators, got.Tags = nil, nil, nil
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if model.Names(b.Authors) != "Arthur C. Clarke" || model.Names(b.Tags) != "fantasy, science fiction" || len(b.Translators) != 0 {
		t.Errorf("authors %q tags %q translators %d", model.Names(b.Authors), model.Names(b.Tags), len(b.Translators))
	}
	if phrases[0] != "2010 Clarke" {
		t.Errorf("phrase = %q, want title without subtitle and the surname", phrases[0])
	}

	// Another edition of the same work: only the work's details.
	b, err = f.Identify(ctx, "8371694261", "Odyseja kosmiczna 2010", "Arthur C. Clarke")
	if err != nil {
		t.Fatal(err)
	}
	if b.ISBN13 != "9788371694264" || b.ISBN10 != "8371694261" || b.SeriesName != "Odyseja Kosmiczna" ||
		b.Publisher != "" || b.PublishDate != "" || b.PageCount != 0 || b.CoverURL != "" {
		t.Errorf("other edition: %+v", b)
	}

	if _, err := f.Identify(ctx, "9780441172719", "Dune", "Frank Herbert"); !errors.Is(err, httpjson.ErrNotFound) {
		t.Errorf("unknown ISBN: %v", err)
	}
	if _, err := f.GetISBN(ctx, "9788381886161"); !errors.Is(err, httpjson.ErrNotFound) {
		t.Errorf("GetISBN: %v", err)
	}
}

func TestSearch(t *testing.T) {
	var phrases []string
	results := [][2]string{
		{"/ksiazka/4942534/diuna", "Diuna"},
		{"/ksiazka/4942534/diuna", "Diuna"}, // listed twice
		{"/ksiazka/5051954/odyseja-kosmiczna-2010", "Odyseja kosmiczna 2010"},
		{"/ksiazka/9/gone", "Gone"},
	}
	f := serve(t, results, pages, &phrases)

	books, err := f.Search(context.Background(), "Diuna", "Frank Herbert", 8)
	if err != nil {
		t.Fatal(err)
	}
	if len(books) != 2 || books[0].Title != "Diuna" || books[1].Title != "Odyseja kosmiczna 2010" {
		t.Fatalf("books = %v", books)
	}
	d := books[0]
	if model.Names(d.Translators) != "Marek Marszał" || d.PublishDate != "2024" || d.SeriesNumber != 1 || d.Publisher != "Rebis" {
		t.Errorf("Diuna: %+v translators %q", d, model.Names(d.Translators))
	}
	if phrases[0] != "Diuna Herbert" {
		t.Errorf("phrase = %q", phrases[0])
	}
	if books, err := f.Search(context.Background(), "Diuna", "", 1); err != nil || len(books) != 1 {
		t.Errorf("limit 1: %d books, err %v", len(books), err)
	}
}

func TestSeries(t *testing.T) {
	for in, want := range map[string]struct {
		name string
		n    int64
	}{
		"Odyseja Kosmiczna (tom 2)":   {"Odyseja Kosmiczna", 2},
		"Wiedźmin (tom 1-2)":          {"Wiedźmin", 1},
		"Saga o ludziach lodu":        {"Saga o ludziach lodu", 0},
		"":                            {"", 0},
		"Świat Dysku (tom 0.5) ":      {"Świat Dysku", 0},
		"Kroniki Diuny (tom 6)":       {"Kroniki Diuny", 6},
		"Harry Potter (tom\n      7)": {"Harry Potter", 7},
	} {
		name, n := series(strings.Join(strings.Fields(in), " "))
		if name != want.name || n != want.n {
			t.Errorf("series(%q) = %q, %d; want %q, %d", in, name, n, want.name, want.n)
		}
	}
}
