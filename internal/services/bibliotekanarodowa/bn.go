// Package bibliotekanarodowa looks books up in the catalogue of the National
// Library of Poland. Records are MARC 21, which carries per-edition
// translator and narrator credits.
// https://data.bn.org.pl/docs/bibs
package bibliotekanarodowa

import (
	"cmp"
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
	"xiazki/internal/services/marc"
	"xiazki/internal/utils"
)

type response struct {
	Bibs []record `json:"bibs"`
}

type record struct {
	Deleted         bool   `json:"deleted"`
	Kind            string `json:"kind"`
	PublicationYear string `json:"publicationYear"`
	Marc            struct {
		Fields []map[string]json.RawMessage `json:"fields"`
	} `json:"marc"`
}

// field is a MARC data field; control fields (00x) are plain strings.
type field struct {
	Ind2      string              `json:"ind2"`
	Subfields []map[string]string `json:"subfields"`
}

// sub returns the first value of subfield code.
func (f field) sub(code string) string {
	for _, s := range f.Subfields {
		if v, ok := s[code]; ok {
			return v
		}
	}
	return ""
}

func (f field) subs(code string) []string {
	var out []string
	for _, s := range f.Subfields {
		if v, ok := s[code]; ok {
			out = append(out, v)
		}
	}
	return out
}

// fields returns the data fields with the given tag, in record order.
func (r *record) fields(tag string) []field {
	var out []field
	for _, m := range r.Marc.Fields {
		raw, ok := m[tag]
		if !ok {
			continue
		}
		var f field
		if json.Unmarshal(raw, &f) == nil {
			out = append(out, f)
		}
	}
	return out
}

func (r *record) control(tag string) string {
	for _, m := range r.Marc.Fields {
		if raw, ok := m[tag]; ok {
			var s string
			if json.Unmarshal(raw, &s) == nil {
				return s
			}
		}
	}
	return ""
}

const (
	maxTags = 5
	// The API returns records oldest first and has no sort, so searches take
	// a large page and rank it locally.
	searchPage = 100
)

// kinds are the record kinds worth offering; others are films, sheet music,
// articles, leaflets, etc.
var kinds = map[string]bool{"książka": true, "audiobook": true}

type Fetcher struct {
	BaseURL string
}

func NewFetcher() *Fetcher {
	return &Fetcher{BaseURL: "https://data.bn.org.pl/api/institutions"}
}

func (f *Fetcher) Name() string { return "Biblioteka Narodowa" }

func (f *Fetcher) get(ctx context.Context, q url.Values) ([]record, error) {
	var resp response
	if err := httpjson.Get(ctx, f.BaseURL+"/bibs.json?"+q.Encode(), &resp); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(resp.Bibs, func(r record) bool { return r.Deleted || !kinds[r.Kind] }), nil
}

// GetISBN returns httpjson.ErrNotFound when there is no match.
func (f *Fetcher) GetISBN(ctx context.Context, isbn string) (*model.Book, error) {
	recs, err := f.get(ctx, url.Values{"isbnIssn": {isbn}, "limit": {"10"}})
	if err != nil {
		return nil, err
	}
	if len(recs) == 0 {
		return nil, httpjson.ErrNotFound
	}
	// A record may also list ISBNs of other volumes; prefer one that has ours
	// as its own.
	isbn10, isbn13 := utils.ISBNPair(isbn)
	best := &recs[0]
	for i := range recs {
		if b10, b13 := isbns(&recs[i]); (b10 != "" && b10 == isbn10) || (b13 != "" && b13 == isbn13) {
			best = &recs[i]
			break
		}
	}
	return toBook(best), nil
}

// Search returns up to limit editions matching title and/or author, ordered
// by rank.
func (f *Fetcher) Search(ctx context.Context, title, author string, limit int) ([]*model.Book, error) {
	q := url.Values{"limit": {strconv.Itoa(searchPage)}}
	if title != "" {
		q.Set("title", title)
	}
	if author != "" {
		q.Set("author", author)
	}
	recs, err := f.get(ctx, q)
	if err != nil {
		return nil, err
	}
	books := make([]*model.Book, len(recs))
	for i := range recs {
		books[i] = toBook(&recs[i])
	}
	return rank(books, title)[:min(limit, len(books))], nil
}

// rank orders search results: Polish editions first, then exact title
// matches, then the newest edition of each translation, then reprints.
// Without the last step one popular translation's reprints would fill the
// list and hide the others.
func rank(books []*model.Book, title string) []*model.Book {
	tier := func(b *model.Book) int {
		return 2*b2i(b.Language == "pl") + b2i(sameTitle(b.Title, title))
	}
	slices.SortStableFunc(books, func(a, b *model.Book) int {
		return cmp.Or(cmp.Compare(tier(b), tier(a)), strings.Compare(b.PublishDate, a.PublishDate))
	})
	type key struct {
		tier         int
		translations string
	}
	seen := map[key]bool{}
	reprint := map[*model.Book]bool{}
	for _, b := range books {
		k := key{tier(b), model.Names(b.Translators)}
		reprint[b] = seen[k]
		seen[k] = true
	}
	slices.SortStableFunc(books, func(a, b *model.Book) int {
		return cmp.Or(cmp.Compare(tier(b), tier(a)), cmp.Compare(b2i(reprint[a]), b2i(reprint[b])))
	})
	return books
}

// sameTitle reports whether a title is exactly the searched one; it ranks
// "Diuna" above "Diuna: ród Corrinów".
func sameTitle(title, query string) bool {
	return query != "" && strings.EqualFold(title, strings.TrimSpace(query))
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

var (
	yearRe  = regexp.MustCompile(`\b\d{4}\b`)
	intRe   = regexp.MustCompile(`\d+`)
	pagesRe = regexp.MustCompile(`\bs\.|\bstr`)
	// initialRe matches a heading ending in an initial ("Anderson, Kevin J."),
	// whose dot belongs to the name.
	initialRe = regexp.MustCompile(`(^|[\s.])\p{L}\.$`)
)

func toBook(r *record) *model.Book {
	b := &model.Book{}
	b.ISBN10, b.ISBN13 = isbns(r)

	if t := httpjson.First(r.fields("245")); len(t.Subfields) > 0 {
		b.Title = trim(t.sub("a"))
		if s := trim(t.sub("b")); s != "" {
			b.Title += ": " + s
		}
		for _, n := range t.subs("n") {
			b.Title += ". " + trim(n)
		}
	}

	for _, f := range r.fields("100") {
		b.Authors = appendPerson(b.Authors, f.sub("a"))
	}
	for _, f := range r.fields("700") {
		if f.sub("t") != "" {
			continue // entry for a contained work, not a contributor
		}
		switch strings.ToLower(trim(f.sub("e"))) {
		case "autor":
			b.Authors = appendPerson(b.Authors, f.sub("a"))
		case "tłumaczenie":
			b.Translators = appendPerson(b.Translators, f.sub("a"))
		case "wykonanie", "lektor", "czytanie":
			b.Narrators = appendPerson(b.Narrators, f.sub("a"))
		}
	}

	imprint := slices.Concat(r.fields("264"), r.fields("260"))
	for _, f := range imprint {
		if f.Ind2 != "" && f.Ind2 != " " && f.Ind2 != "1" {
			continue // 264 ind2 other than 1 is distribution/manufacture/copyright
		}
		b.Publisher = cmp.Or(b.Publisher, trim(f.sub("b")))
		if y := yearRe.FindString(f.sub("c")); y != "" && b.PublishDate == "" {
			b.PublishDate = y
		}
	}
	if b.PublishDate == "" {
		b.PublishDate = yearRe.FindString(r.PublicationYear)
	}
	b.PublishDate = model.NormalizeDate(b.PublishDate)

	if ext := httpjson.First(r.fields("300")).sub("a"); pagesRe.MatchString(ext) {
		b.PageCount, _ = strconv.ParseInt(intRe.FindString(ext), 10, 64)
	}

	lang := httpjson.First(r.fields("041")).sub("a")
	if c := r.control("008"); lang == "" && len(c) >= 38 {
		lang = strings.TrimSpace(c[35:38])
	}
	b.Language = marc.Language(lang)

	b.SeriesName, b.SeriesNumber = series(r.fields("490"))

	for _, f := range r.fields("520") {
		if s := strings.TrimSpace(f.sub("a")); s != "" {
			b.Summary = s
			break
		}
	}

	var tags []string
	for _, f := range r.fields("655") {
		if t := trim(f.sub("a")); t != "" && !strings.Contains(t, ",") && !slices.Contains(tags, t) && len(tags) < maxTags {
			tags = append(tags, t)
		}
	}
	b.Tags = model.TagsFromNames(strings.Join(tags, ","))
	return b
}

// isbns returns the record's own valid ISBN-10 and ISBN-13 ($z holds
// cancelled ones and is ignored).
func isbns(r *record) (isbn10, isbn13 string) {
	for _, f := range r.fields("020") {
		isbn, err := utils.StringToISBN(strings.ToUpper(f.sub("a")))
		if err != nil {
			continue
		}
		if len(isbn) == 10 {
			isbn10 = cmp.Or(isbn10, isbn)
		} else {
			isbn13 = cmp.Or(isbn13, isbn)
		}
	}
	return isbn10, isbn13
}

// series picks the work's own series: a statement with " / Author" beats a
// bare publisher's series.
func series(fs []field) (string, int64) {
	if len(fs) == 0 {
		return "", 0
	}
	best := fs[0]
	for _, f := range fs {
		if strings.Contains(f.sub("a"), " / ") {
			best = f
			break
		}
	}
	name, _, _ := strings.Cut(best.sub("a"), " / ")
	n, _ := strconv.ParseInt(intRe.FindString(best.sub("v")), 10, 64)
	return trim(name), n
}

// appendPerson adds a MARC "Surname, Given" heading as "Given Surname", the
// form other sources use (people are deduplicated by exact name).
func appendPerson(people []*model.Person, heading string) []*model.Person {
	name := strings.TrimRight(strings.TrimSpace(heading), " /:;=,")
	if !initialRe.MatchString(name) {
		name = strings.TrimSuffix(name, ".")
	}
	if last, first, ok := strings.Cut(name, ", "); ok {
		name = first + " " + last
	}
	if name == "" || slices.ContainsFunc(people, func(p *model.Person) bool { return p.Name == name }) {
		return people
	}
	return append(people, &model.Person{Name: name})
}

// trim drops ISBD punctuation that MARC leaves at the end of subfields.
func trim(s string) string {
	return strings.TrimRight(strings.TrimSpace(s), " /:;=,.")
}
