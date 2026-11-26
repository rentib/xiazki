// Package googlebooks looks books up by ISBN in the Google Books API.
// https://developers.google.com/books/docs/v1/using
package googlebooks

import (
	"context"
	"html"
	"net/url"
	"regexp"
	"slices"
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
	q := url.Values{"q": {"isbn:" + isbn}}
	if f.apiKey != "" {
		q.Set("key", f.apiKey)
	}
	var resp volumes
	if err := httpjson.Get(ctx, f.BaseURL+"?"+q.Encode(), &resp); err != nil {
		return nil, err
	}
	if len(resp.Items) == 0 {
		return nil, httpjson.ErrNotFound
	}
	// Search may return loosely related volumes; prefer an exact ISBN match.
	v := resp.Items[0].VolumeInfo
	for _, it := range resp.Items {
		if it.VolumeInfo.isbn("ISBN_13") == isbn || it.VolumeInfo.isbn("ISBN_10") == isbn {
			v = it.VolumeInfo
			break
		}
	}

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
	return b, nil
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
