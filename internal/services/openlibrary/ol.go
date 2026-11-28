// Package openlibrary looks books up by ISBN, title or author in the Open Library API.
// https://openlibrary.org/developers/api
package openlibrary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
	"xiazki/internal/services/marc"
	"xiazki/internal/utils"
)

type key struct {
	Key string `json:"key"`
}

type edition struct {
	Title         string   `json:"title"`
	Subtitle      string   `json:"subtitle"`
	Publishers    []string `json:"publishers"`
	PublishDate   string   `json:"publish_date"`
	NumberOfPages int64    `json:"number_of_pages"`
	ISBN10        []string `json:"isbn_10"`
	ISBN13        []string `json:"isbn_13"`
	Languages     []key    `json:"languages"`
	Covers        []int64  `json:"covers"`
	Works         []key    `json:"works"`
	Authors       []key    `json:"authors"`
	Description   text     `json:"description"`
}

type work struct {
	Description text     `json:"description"`
	Subjects    []string `json:"subjects"`
	Covers      []int64  `json:"covers"`
	Authors     []struct {
		Author key `json:"author"`
	} `json:"authors"`
}

type author struct {
	Name string `json:"name"`
}

// text is a string that Open Library sometimes wraps as {"type", "value"}.
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*t = text(s)
		return nil
	}
	var obj struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}
	*t = text(obj.Value)
	return nil
}

const maxTags = 5

type Fetcher struct {
	BaseURL string
}

func NewFetcher() *Fetcher { return &Fetcher{BaseURL: "https://openlibrary.org"} }

func (f *Fetcher) Name() string { return "Open Library" }

// GetISBN returns httpjson.ErrNotFound when there is no match. Failures to
// load the work or authors are tolerated; only the edition is required.
func (f *Fetcher) GetISBN(ctx context.Context, isbn string) (*model.Book, error) {
	var ed edition
	if err := httpjson.Get(ctx, f.BaseURL+"/isbn/"+isbn+".json", &ed); err != nil {
		return nil, err
	}
	var w work
	if len(ed.Works) > 0 {
		if err := httpjson.Get(ctx, f.BaseURL+ed.Works[0].Key+".json", &w); err != nil && !errors.Is(err, httpjson.ErrNotFound) {
			return nil, err
		}
	}

	authorKeys := ed.Authors
	if len(authorKeys) == 0 {
		for _, a := range w.Authors {
			authorKeys = append(authorKeys, a.Author)
		}
	}
	people := make([]*model.Person, len(authorKeys))
	var wg sync.WaitGroup
	for i, k := range authorKeys {
		wg.Go(func() {
			var a author
			if err := httpjson.Get(ctx, f.BaseURL+k.Key+".json", &a); err == nil && a.Name != "" {
				people[i] = &model.Person{Name: strings.TrimSpace(a.Name)}
			}
		})
	}
	wg.Wait()

	b := &model.Book{
		Title:       ed.Title,
		Summary:     string(w.Description),
		ISBN10:      httpjson.First(ed.ISBN10),
		ISBN13:      httpjson.First(ed.ISBN13),
		Publisher:   httpjson.First(ed.Publishers),
		PublishDate: model.NormalizeDate(ed.PublishDate),
		PageCount:   ed.NumberOfPages,
		CoverURL:    cover(ed.Covers, w.Covers),
		Tags:        model.TagsFromNames(strings.Join(subjects(w.Subjects), ",")),
	}
	if ed.Subtitle != "" {
		b.Title += ": " + ed.Subtitle
	}
	if b.Summary == "" {
		b.Summary = string(ed.Description)
	}
	if l := httpjson.First(ed.Languages).Key; l != "" {
		b.Language = marc.Language(strings.TrimPrefix(l, "/languages/"))
	}
	for _, p := range people {
		if p != nil {
			b.Authors = append(b.Authors, p)
		}
	}
	return b, nil
}

type searchEdition struct {
	Title       string   `json:"title"`
	Subtitle    string   `json:"subtitle"`
	ISBN        []string `json:"isbn"` // ISBN-10s and ISBN-13s mixed
	Publisher   []string `json:"publisher"`
	PublishDate []string `json:"publish_date"`
	Language    []string `json:"language"`
	CoverI      int64    `json:"cover_i"`
}

type searchResponse struct {
	Docs []struct {
		Title      string   `json:"title"`
		Subtitle   string   `json:"subtitle"`
		AuthorName []string `json:"author_name"`
		CoverI     int64    `json:"cover_i"`
		Subject    []string `json:"subject"`
		Editions   struct {
			Docs []searchEdition `json:"docs"`
		} `json:"editions"`
	} `json:"docs"`
}

// searchFields asks for each work's best-matching edition too; the edition
// sub-docs come back empty unless "key" and bare "editions" are requested.
const searchFields = "key,title,subtitle,author_name,cover_i,subject," +
	"editions,editions.key,editions.title,editions.subtitle,editions.isbn," +
	"editions.publisher,editions.publish_date,editions.language,editions.cover_i"

// Search returns up to limit works matching title and/or author, each
// described by its best-matching edition (ISBN, publisher, date, language,
// cover) when Open Library has one; authors and tags come from the work.
// Page counts are not available from search.
func (f *Fetcher) Search(ctx context.Context, title, author string, limit int) ([]*model.Book, error) {
	q := url.Values{
		"limit":  {strconv.Itoa(limit)},
		"fields": {searchFields},
	}
	if title != "" {
		q.Set("title", title)
	}
	if author != "" {
		q.Set("author", author)
	}
	var resp searchResponse
	if err := httpjson.Get(ctx, f.BaseURL+"/search.json?"+q.Encode(), &resp); err != nil {
		return nil, err
	}
	books := make([]*model.Book, len(resp.Docs))
	for i, d := range resp.Docs {
		b := &model.Book{
			Title:    d.Title,
			CoverURL: cover([]int64{d.CoverI}),
			Authors:  model.PeopleFromNames(strings.Join(d.AuthorName, ",")),
			Tags:     model.TagsFromNames(strings.Join(subjects(d.Subject), ",")),
		}
		if d.Subtitle != "" {
			b.Title += ": " + d.Subtitle
		}
		if len(d.Editions.Docs) > 0 {
			applyEdition(b, d.Editions.Docs[0], d.CoverI)
		}
		books[i] = b
	}
	return books, nil
}

// applyEdition fills b's edition fields from a search edition.
func applyEdition(b *model.Book, e searchEdition, workCover int64) {
	if e.Title != "" {
		b.Title = e.Title
		if e.Subtitle != "" {
			b.Title += ": " + e.Subtitle
		}
	}
	for _, isbn := range e.ISBN {
		switch {
		case b.ISBN10 == "" && utils.IsValidISBN10(isbn):
			b.ISBN10 = isbn
		case b.ISBN13 == "" && utils.IsValidISBN13(isbn):
			b.ISBN13 = isbn
		}
	}
	b.Publisher = httpjson.First(e.Publisher)
	b.PublishDate = model.NormalizeDate(httpjson.First(e.PublishDate))
	if l := httpjson.First(e.Language); l != "" {
		b.Language = marc.Language(l)
	}
	b.CoverURL = cover([]int64{e.CoverI}, []int64{workCover})
}

// cover uses the first real cover ID (Open Library uses -1 for "none").
func cover(lists ...[]int64) string {
	for _, ids := range lists {
		for _, id := range ids {
			if id > 0 {
				return fmt.Sprintf("https://covers.openlibrary.org/b/id/%d-L.jpg", id)
			}
		}
	}
	return ""
}

// subjects keeps the first few plain subjects, skipping machine tags like
// "nyt:..." and names containing commas (they would split into two tags).
func subjects(s []string) []string {
	var out []string
	for _, x := range s {
		if len(out) == maxTags {
			break
		}
		if !strings.ContainsAny(x, ":,") && len(x) <= 40 {
			out = append(out, x)
		}
	}
	return out
}
