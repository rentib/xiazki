// Package lubimyczytac looks books up on lubimyczytac.pl, the largest Polish
// reader community. It has no API: this scrapes the site's search endpoint
// and book pages, and breaks when their markup changes.
package lubimyczytac

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
	"xiazki/internal/services/scrape"
	"xiazki/internal/utils"

	"golang.org/x/net/html"
)

// maxPages caps the book pages one search fetches: each is a request to a
// site that has asked not to be crawled, and is paced by scrape.
const maxPages = 5

const maxTags = 5

type Fetcher struct {
	BaseURL string
}

func NewFetcher() *Fetcher {
	return &Fetcher{BaseURL: "https://lubimyczytac.pl"}
}

func (f *Fetcher) Name() string { return "Lubimyczytać" }

var header = http.Header{"Accept-Language": {"pl"}}

// GetISBN always returns httpjson.ErrNotFound: the site's search ignores
// ISBNs. Identify looks an ISBN up given its title and author.
func (f *Fetcher) GetISBN(context.Context, string) (*model.Book, error) {
	return nil, httpjson.ErrNotFound
}

// identifyPages caps the search results Identify opens looking for isbn.
const identifyPages = 3

// Identify searches for title and author and returns the book whose page
// lists isbn. A page is one edition; when isbn is only among the work's other
// editions, the work's details (not publisher, date, pages or cover) are
// returned with isbn. httpjson.ErrNotFound when no result matches.
func (f *Fetcher) Identify(ctx context.Context, isbn, title, author string) (*model.Book, error) {
	isbn10, isbn13 := utils.ISBNPair(isbn)
	links, err := f.search(ctx, query(title, author))
	if err != nil {
		return nil, err
	}
	var work *model.Book
	for _, l := range links[:min(len(links), identifyPages)] {
		doc, err := scrape.Get(ctx, f.abs(l), header)
		if err != nil {
			return nil, err
		}
		b := toBook(doc)
		if b.ISBN13 == isbn13 {
			return b, nil
		}
		if work == nil && slices.Contains(editionISBNs(doc), isbn13) {
			work = b
		}
	}
	if work == nil {
		return nil, httpjson.ErrNotFound
	}
	work.ISBN10, work.ISBN13 = isbn10, isbn13
	work.Publisher, work.PublishDate, work.PageCount, work.CoverURL = "", "", 0, ""
	return work, nil
}

// query builds the search phrase Calibre's plugin uses: the title without a
// subtitle (sources append it after a colon) and the author's surname.
func query(title, author string) string {
	title, _, _ = strings.Cut(title, ":")
	fields := strings.Fields(author)
	if len(fields) > 0 {
		author = fields[len(fields)-1]
	}
	return strings.TrimSpace(strings.TrimSpace(title) + " " + author)
}

// Search returns up to limit books matching title and/or author, best first.
func (f *Fetcher) Search(ctx context.Context, title, author string, limit int) ([]*model.Book, error) {
	links, err := f.search(ctx, query(title, author))
	if err != nil {
		return nil, err
	}
	links = links[:min(len(links), limit, maxPages)]
	books := make([]*model.Book, len(links))
	errs := make([]error, len(links))
	var wg sync.WaitGroup
	for i, l := range links {
		wg.Go(func() {
			doc, err := scrape.Get(ctx, f.abs(l), header)
			if err != nil {
				errs[i] = err
				return
			}
			books[i] = toBook(doc)
		})
	}
	wg.Wait()
	out := slices.DeleteFunc(books, func(b *model.Book) bool { return b == nil || b.Title == "" })
	if len(out) == 0 && len(links) > 0 {
		return nil, errors.Join(errs...)
	}
	return out, nil
}

var bookLinkRe = regexp.MustCompile(`^(?:https://lubimyczytac\.pl)?(/ksiazka/\d+/[^/?#]+)$`)

// search returns the book page paths the site's search lists for phrase.
// The search page itself loads results by script, from this endpoint, which
// ignores ISBNs.
func (f *Fetcher) search(ctx context.Context, phrase string) ([]string, error) {
	form := url.Values{"page": {"1"}, "listId": {"search"}, "phrase": {phrase}}
	body, err := scrape.PostForm(ctx, f.BaseURL+"/searcher/getNextResults/ksiazki", form,
		http.Header{"X-Requested-With": {"XMLHttpRequest"}, "Accept-Language": {"pl"}})
	if err != nil {
		return nil, err
	}
	var resp struct {
		Code string `json:"code"`
		Data struct {
			Content string `json:"content"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("lubimyczytac search: %w", err)
	}
	doc, err := html.Parse(strings.NewReader(resp.Data.Content))
	if err != nil {
		return nil, err
	}
	var links []string
	for _, a := range scrape.FindAll(doc, scrape.Class("book-card__title")) {
		if m := bookLinkRe.FindStringSubmatch(scrape.Attr(a, "href")); m != nil && !slices.Contains(links, m[1]) {
			links = append(links, m[1])
		}
	}
	return links, nil
}

func (f *Fetcher) abs(path string) string { return f.BaseURL + path }

func toBook(doc *html.Node) *model.Book {
	d := details(doc)
	b := &model.Book{
		Title:       scrape.Text(scrape.Find(doc, scrape.All(scrape.Tag("h1"), scrape.Class("book__title")))),
		Summary:     scrape.Text(scrape.Find(doc, scrape.ID("book-description"))),
		Publisher:   scrape.Text(scrape.Find(doc, scrape.All(scrape.Tag("a"), scrape.AttrContains("href", "/wydawnictwo/")))),
		PublishDate: date(scrape.Text(d["Data wydania"])),
		Language:    languages[strings.ToLower(scrape.Text(d["Język"]))],
		CoverURL:    scrape.Attr(scrape.Find(doc, scrape.AttrIs("property", "og:image")), "content"),
	}
	b.PageCount, _ = strconv.ParseInt(scrape.Text(d["Liczba stron"]), 10, 64)
	if isbn, err := utils.StringToISBN(strings.ToUpper(scrape.Text(d["ISBN"]))); err == nil {
		b.ISBN10, b.ISBN13 = utils.ISBNPair(isbn)
	}
	b.SeriesName, b.SeriesNumber = series(scrape.Text(d["Cykl"]))

	var authors []string
	for _, a := range scrape.FindAll(doc, scrape.All(scrape.Tag("a"), scrape.Class("author-chip"))) {
		if n := scrape.Text(a); n != "" && !slices.Contains(authors, n) {
			authors = append(authors, n)
		}
	}
	if len(authors) == 0 {
		for _, m := range scrape.FindAll(doc, scrape.AttrIs("property", "books:author")) {
			authors = append(authors, scrape.Attr(m, "content"))
		}
	}
	b.Authors = model.PeopleFromNames(strings.Join(authors, ","))
	var translators []string
	for _, a := range scrape.FindAll(d["Tłumacz"], scrape.Tag("a")) {
		translators = append(translators, scrape.Text(a))
	}
	b.Translators = model.PeopleFromNames(strings.Join(translators, ","))

	var tags []string
	for _, t := range strings.Split(scrape.Text(d["Kategoria"]), ",") {
		if t = strings.TrimSpace(t); t != "" && len(tags) < maxTags {
			tags = append(tags, t)
		}
	}
	b.Tags = model.TagsFromNames(strings.Join(tags, ","))
	return b
}

// details maps the book details list's labels ("Liczba stron") to their
// values; the first of a label wins (some repeat for small screens).
func details(doc *html.Node) map[string]*html.Node {
	out := map[string]*html.Node{}
	dl := scrape.Find(scrape.Find(doc, scrape.ID("book-details")), scrape.Tag("dl"))
	var label string
	for _, n := range scrape.FindAll(dl, func(n *html.Node) bool { return n.Data == "dt" || n.Data == "dd" }) {
		switch n.Data {
		case "dt":
			label = strings.TrimSuffix(scrape.Text(n), ":")
		case "dd":
			if _, ok := out[label]; !ok && label != "" {
				out[label] = n
			}
			label = ""
		}
	}
	return out
}

// editionISBNs lists the ISBNs of all the work's editions, which the page
// passes to its price-comparison widget.
func editionISBNs(doc *html.Node) []string {
	var out []string
	for _, n := range scrape.FindAll(doc, scrape.AttrContains("data-buybox-url", "number")) {
		u, err := url.Parse(scrape.Attr(n, "data-buybox-url"))
		if err != nil {
			continue
		}
		for _, s := range u.Query()["number[]"] {
			if isbn, err := utils.StringToISBN(s); err == nil {
				_, isbn13 := utils.ISBNPair(isbn)
				out = append(out, isbn13)
			}
		}
	}
	return out
}

var seriesRe = regexp.MustCompile(`^(.*?)\s*\(tom\s+(\d+)[^)]*\)$`)

// series splits "Odyseja Kosmiczna (tom 2)" into name and number.
func series(s string) (string, int64) {
	m := seriesRe.FindStringSubmatch(s)
	if m == nil {
		return s, 0
	}
	n, _ := strconv.ParseInt(m[2], 10, 64)
	return m[1], n
}

// date normalizes the edition date. The site records a year it knows no
// more of as 1 January, which would otherwise read as an exact day.
func date(s string) string {
	s = model.NormalizeDate(s)
	return strings.TrimSuffix(s, "-01-01")
}

// languages maps the site's Polish language names to ISO 639-1.
var languages = map[string]string{
	"polski": "pl", "angielski": "en", "niemiecki": "de", "francuski": "fr",
	"hiszpański": "es", "włoski": "it", "rosyjski": "ru", "ukraiński": "uk",
	"czeski": "cs", "słowacki": "sk", "portugalski": "pt", "niderlandzki": "nl",
	"szwedzki": "sv", "norweski": "no", "duński": "da", "fiński": "fi",
	"japoński": "ja", "chiński": "zh", "koreański": "ko", "łaciński": "la",
}
