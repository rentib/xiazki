// Package googlebooks looks books up by ISBN, title or author in the Google Books API.
// https://developers.google.com/books/docs/v1/using
package googlebooks

import (
	"context"
	"html"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
)

type volumes struct {
	Items []struct {
		VolumeInfo volumeInfo `json:"volumeInfo"`
	} `json:"items"`
}

type volumeInfo struct {
	Title               string   `json:"title"`
	Subtitle            string   `json:"subtitle"`
	Authors             []string `json:"authors"`
	Publisher           string   `json:"publisher"`
	PublishedDate       string   `json:"publishedDate"`
	Description         string   `json:"description"`
	PageCount           int64    `json:"pageCount"`
	Categories          []string `json:"categories"`
	Language            string   `json:"language"`
	IndustryIdentifiers []struct {
		Type       string `json:"type"`
		Identifier string `json:"identifier"`
	} `json:"industryIdentifiers"`
	ImageLinks map[string]string `json:"imageLinks"`
	SeriesInfo *struct {
		VolumeSeries []struct {
			OrderNumber int64 `json:"orderNumber"`
		} `json:"volumeSeries"`
	} `json:"seriesInfo"`
}

func (v *volumeInfo) isbn(kind string) string {
	for _, id := range v.IndustryIdentifiers {
		if id.Type == kind {
			return id.Identifier
		}
	}
	return ""
}

type Fetcher struct {
	apiKey  string
	BaseURL string
}

func NewFetcher(apiKey string) *Fetcher {
	return &Fetcher{apiKey: apiKey, BaseURL: "https://www.googleapis.com/books/v1/volumes"}
}

func (f *Fetcher) Name() string { return "Google Books" }

// GetISBN returns httpjson.ErrNotFound when there is no match.
func (f *Fetcher) GetISBN(ctx context.Context, isbn string) (*model.Book, error) {
	items, err := f.query(ctx, "isbn:"+isbn, 10)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, httpjson.ErrNotFound
	}
	// Search may return loosely related volumes; prefer an exact ISBN match.
	v := items[0]
	for _, it := range items {
		if it.isbn("ISBN_13") == isbn || it.isbn("ISBN_10") == isbn {
			v = it
			break
		}
	}
	return toBook(v), nil
}

// Search returns up to limit volumes matching title and/or author.
func (f *Fetcher) Search(ctx context.Context, title, author string, limit int) ([]*model.Book, error) {
	var terms []string
	if title != "" {
		terms = append(terms, "intitle:"+phrase(title))
	}
	if author != "" {
		terms = append(terms, "inauthor:"+phrase(author))
	}
	items, err := f.query(ctx, strings.Join(terms, " "), limit)
	if err != nil {
		return nil, err
	}
	books := make([]*model.Book, len(items))
	for i, v := range items {
		books[i] = toBook(v)
	}
	return books, nil
}

// phrase quotes multi-word search terms so they match as a phrase.
func phrase(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), `"`, "")
	if strings.ContainsAny(s, " \t") {
		return `"` + s + `"`
	}
	return s
}

func (f *Fetcher) query(ctx context.Context, q string, limit int) ([]volumeInfo, error) {
	params := url.Values{"q": {q}, "maxResults": {strconv.Itoa(min(max(limit, 1), 40))}}
	if f.apiKey != "" {
		params.Set("key", f.apiKey)
	}
	var resp volumes
	if err := httpjson.Get(ctx, f.BaseURL+"?"+params.Encode(), &resp); err != nil {
		return nil, err
	}
	out := make([]volumeInfo, len(resp.Items))
	for i, it := range resp.Items {
		out[i] = it.VolumeInfo
	}
	return out, nil
}

func toBook(v volumeInfo) *model.Book {
	b := &model.Book{
		Title:       v.Title,
		Summary:     stripHTML(v.Description),
		ISBN10:      v.isbn("ISBN_10"),
		ISBN13:      v.isbn("ISBN_13"),
		Language:    v.Language,
		Publisher:   v.Publisher,
		PublishDate: model.NormalizeDate(v.PublishedDate),
		PageCount:   v.PageCount,
		CoverURL:    cover(v.ImageLinks),
		Authors:     model.PeopleFromNames(strings.Join(v.Authors, ",")),
		Tags:        model.TagsFromNames(strings.Join(categories(v.Categories), ",")),
	}
	if v.Subtitle != "" {
		b.Title += ": " + v.Subtitle
	}
	if v.SeriesInfo != nil && len(v.SeriesInfo.VolumeSeries) > 0 {
		b.SeriesNumber = v.SeriesInfo.VolumeSeries[0].OrderNumber
	}
	return b
}

var tagRe = regexp.MustCompile(`<[^>]*>`)

// stripHTML turns Google's HTML descriptions into plain text.
func stripHTML(s string) string {
	s = strings.NewReplacer("<br>", "\n", "<br/>", "\n", "<br />", "\n", "</p>", "\n\n").Replace(s)
	return strings.TrimSpace(html.UnescapeString(tagRe.ReplaceAllString(s, "")))
}

// cover picks the largest image, forcing https and dropping the page-curl effect.
func cover(links map[string]string) string {
	for _, k := range []string{"extraLarge", "large", "medium", "small", "thumbnail", "smallThumbnail"} {
		if u := links[k]; u != "" {
			u = strings.Replace(u, "http://", "https://", 1)
			return strings.ReplaceAll(u, "&edge=curl", "")
		}
	}
	return ""
}

// categories splits "Fiction / Science Fiction / General" into its parts,
// dropping the meaningless "General".
func categories(cats []string) []string {
	var out []string
	for _, c := range cats {
		for _, part := range strings.Split(c, "/") {
			part = strings.TrimSpace(part)
			if part != "" && part != "General" && !slices.Contains(out, part) {
				out = append(out, part)
			}
		}
	}
	return out
}
