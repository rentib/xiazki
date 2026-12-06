// Package hardcover looks books up in Hardcover's GraphQL API, which needs a
// personal API token (hardcover.app → Settings → Hardcover API).
// https://docs.hardcover.app/api/getting-started/
package hardcover

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"

	"xiazki/internal/model"
	"xiazki/internal/services/httpjson"
	"xiazki/internal/utils"
)

const maxTags = 5

type Fetcher struct {
	token   string
	BaseURL string
}

// NewFetcher takes the API token as Hardcover shows it, with or without the
// "Bearer " prefix.
func NewFetcher(token string) *Fetcher {
	if !strings.HasPrefix(token, "Bearer ") {
		token = "Bearer " + token
	}
	return &Fetcher{token: token, BaseURL: "https://api.hardcover.app/v1/graphql"}
}

func (f *Fetcher) Name() string { return "Hardcover" }

const editionQuery = `query Edition($where: editions_bool_exp!) {
  editions(where: $where, limit: 1) {
    title subtitle isbn_10 isbn_13 pages release_date
    publisher { name }
    language { code2 }
    image { url }
    contributions { contribution author { name } }
    book {
      title subtitle description
      image { url }
      cached_tags
      contributions { contribution author { name } }
      featured_book_series { position series { name } }
    }
  }
}`

const searchQuery = `query Search($q: String!, $n: Int!) {
  search(query: $q, query_type: "Book", per_page: $n, page: 1) { results }
}`

type contribution struct {
	Contribution *string `json:"contribution"` // nil for the author
	Author       *struct {
		Name string `json:"name"`
	} `json:"author"`
}

type image struct {
	URL string `json:"url"`
}

type edition struct {
	Title       string                 `json:"title"`
	Subtitle    string                 `json:"subtitle"`
	ISBN10      string                 `json:"isbn_10"`
	ISBN13      string                 `json:"isbn_13"`
	Pages       int64                  `json:"pages"`
	ReleaseDate string                 `json:"release_date"`
	Publisher   *struct{ Name string } `json:"publisher"`
	Language    *struct {
		Code2 string `json:"code2"`
	} `json:"language"`
	Image         *image         `json:"image"`
	Contributions []contribution `json:"contributions"`
	Book          struct {
		Title              string          `json:"title"`
		Subtitle           string          `json:"subtitle"`
		Description        string          `json:"description"`
		Image              *image          `json:"image"`
		CachedTags         json.RawMessage `json:"cached_tags"`
		Contributions      []contribution  `json:"contributions"`
		FeaturedBookSeries *struct {
			Position float64 `json:"position"`
			Series   *struct {
				Name string `json:"name"`
			} `json:"series"`
		} `json:"featured_book_series"`
	} `json:"book"`
}

// GetISBN returns httpjson.ErrNotFound when there is no match.
func (f *Fetcher) GetISBN(ctx context.Context, isbn string) (*model.Book, error) {
	isbn10, isbn13 := utils.ISBNPair(isbn)
	or := []any{map[string]any{"isbn_13": map[string]string{"_eq": isbn13}}}
	if isbn10 != "" {
		or = append(or, map[string]any{"isbn_10": map[string]string{"_eq": isbn10}})
	}
	var data struct {
		Editions []edition `json:"editions"`
	}
	if err := f.query(ctx, editionQuery, map[string]any{"where": map[string]any{"_or": or}}, &data); err != nil {
		return nil, err
	}
	if len(data.Editions) == 0 {
		return nil, httpjson.ErrNotFound
	}
	return editionToBook(data.Editions[0]), nil
}

// Search returns up to limit books matching title and/or author. Results are
// works, not editions, so they carry no ISBN or publisher.
func (f *Fetcher) Search(ctx context.Context, title, author string, limit int) ([]*model.Book, error) {
	var data struct {
		Search struct {
			Results struct {
				Hits []struct {
					Document document `json:"document"`
				} `json:"hits"`
			} `json:"results"`
		} `json:"search"`
	}
	vars := map[string]any{"q": strings.TrimSpace(title + " " + author), "n": max(limit, 1)}
	if err := f.query(ctx, searchQuery, vars, &data); err != nil {
		return nil, err
	}
	var books []*model.Book
	for _, h := range data.Search.Results.Hits {
		books = append(books, h.Document.toBook())
	}
	return books, nil
}

// query posts a GraphQL query and decodes its data into v.
func (f *Fetcher) query(ctx context.Context, query string, vars map[string]any, v any) error {
	var resp struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	body := map[string]any{"query": query, "variables": vars}
	if err := httpjson.Post(ctx, f.BaseURL, http.Header{"Authorization": {f.token}}, body, &resp); err != nil {
		return err
	}
	if len(resp.Errors) > 0 {
		msgs := make([]string, len(resp.Errors))
		for i, e := range resp.Errors {
			msgs[i] = e.Message
		}
		return fmt.Errorf("hardcover: %s", strings.Join(msgs, "; "))
	}
	if len(resp.Data) == 0 {
		return errors.New("hardcover: empty response")
	}
	return json.Unmarshal(resp.Data, v)
}

func editionToBook(e edition) *model.Book {
	bk := e.Book
	b := &model.Book{
		Title:       title(cmp.Or(e.Title, bk.Title), cmp.Or(e.Subtitle, bk.Subtitle)),
		Summary:     strings.TrimSpace(bk.Description),
		ISBN10:      e.ISBN10,
		ISBN13:      e.ISBN13,
		PageCount:   e.Pages,
		PublishDate: model.NormalizeDate(e.ReleaseDate),
	}
	if e.Publisher != nil {
		b.Publisher = e.Publisher.Name
	}
	if e.Language != nil {
		b.Language = e.Language.Code2
	}
	switch {
	case e.Image != nil && e.Image.URL != "":
		b.CoverURL = e.Image.URL
	case bk.Image != nil:
		b.CoverURL = bk.Image.URL
	}
	contribs := e.Contributions
	if !slices.ContainsFunc(contribs, isAuthor) {
		contribs = bk.Contributions // edition credits often list only e.g. the narrator
	}
	b.Authors, b.Translators, b.Narrators = credits(contribs)
	if s := bk.FeaturedBookSeries; s != nil && s.Series != nil {
		b.SeriesName = s.Series.Name
		b.SeriesNumber = position(s.Position)
	}
	b.Tags = model.TagsFromNames(strings.Join(genres(bk.CachedTags), ","))
	return b
}

func isAuthor(c contribution) bool {
	return c.Contribution == nil || strings.EqualFold(*c.Contribution, "author")
}

// credits splits contributions into authors, translators and narrators;
// other roles (illustrator, editor…) are dropped.
func credits(cs []contribution) (authors, translators, narrators []*model.Person) {
	var a, t, n []string
	for _, c := range cs {
		if c.Author == nil || c.Author.Name == "" {
			continue
		}
		role := ""
		if c.Contribution != nil {
			role = strings.ToLower(*c.Contribution)
		}
		switch role {
		case "", "author":
			a = append(a, c.Author.Name)
		case "translator":
			t = append(t, c.Author.Name)
		case "narrator":
			n = append(n, c.Author.Name)
		}
	}
	join := func(s []string) []*model.Person { return model.PeopleFromNames(strings.Join(s, ",")) }
	return join(a), join(t), join(n)
}

// genres reads the top genre tags from a book's cached_tags, which maps tag
// categories ("Genre", "Mood"…) to tags, most used first.
func genres(raw json.RawMessage) []string {
	var cats map[string][]struct {
		Tag string `json:"tag"`
	}
	if json.Unmarshal(raw, &cats) != nil {
		return nil
	}
	var out []string
	for _, t := range cats["Genre"] {
		if t.Tag != "" && !slices.Contains(out, t.Tag) && len(out) < maxTags {
			out = append(out, t.Tag)
		}
	}
	return out
}

// document is a book search hit (Hardcover searches with Typesense).
type document struct {
	Title                  string   `json:"title"`
	Subtitle               string   `json:"subtitle"`
	AuthorNames            []string `json:"author_names"`
	Description            string   `json:"description"`
	Genres                 []string `json:"genres"`
	Pages                  int64    `json:"pages"`
	ReleaseYear            int      `json:"release_year"`
	SeriesNames            []string `json:"series_names"`
	FeaturedSeriesPosition *float64 `json:"featured_series_position"`
	Image                  *image   `json:"image"`
}

func (d document) toBook() *model.Book {
	b := &model.Book{
		Title:     title(d.Title, d.Subtitle),
		Summary:   strings.TrimSpace(d.Description),
		PageCount: d.Pages,
		Authors:   model.PeopleFromNames(strings.Join(d.AuthorNames, ",")),
		Tags:      model.TagsFromNames(strings.Join(d.Genres[:min(len(d.Genres), maxTags)], ",")),
	}
	if d.ReleaseYear > 0 {
		b.PublishDate = fmt.Sprint(d.ReleaseYear)
	}
	if d.Image != nil {
		b.CoverURL = d.Image.URL
	}
	if len(d.SeriesNames) > 0 {
		b.SeriesName = d.SeriesNames[0]
		if d.FeaturedSeriesPosition != nil {
			b.SeriesNumber = position(*d.FeaturedSeriesPosition)
		}
	}
	return b
}

// title appends a subtitle the way the other sources do.
func title(t, sub string) string {
	if sub == "" {
		return t
	}
	return t + ": " + sub
}

// position keeps whole series positions; 1.5 (a novella between books) has
// no place in an integer series number.
func position(p float64) int64 {
	if p <= 0 || p != math.Trunc(p) {
		return 0
	}
	return int64(p)
}
