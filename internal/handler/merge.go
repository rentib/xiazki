package handler

import (
	"cmp"
	"strings"

	"xiazki/internal/model"
	"xiazki/internal/utils"
)

// minPageCount is the smallest page count trusted when a source has a bigger
// one; some sources report placeholders such as 1.
const minPageCount = 10

// editionKey identifies an edition by ISBN-13 (derived from the ISBN-10 if
// needed). Answers without an ISBN have no key and are never merged.
func editionKey(b *model.Book) string {
	if b.ISBN13 != "" {
		return b.ISBN13
	}
	if b.ISBN10 != "" {
		_, isbn13 := utils.ISBNPair(b.ISBN10)
		return isbn13
	}
	return ""
}

// mergeBooks combines answers for one edition, sorted most trusted first:
// every field comes from the most trusted answer that has it, except that the
// most precise publish date agreeing in year with the most trusted one wins,
// page counts under minPageCount lose to real ones, and a missing series
// number comes from a less trusted answer naming the same series.
func mergeBooks(answers []*model.Book) *model.Book {
	m := *answers[0]
	date := ""
	for _, b := range answers[1:] {
		m.Title = cmp.Or(m.Title, b.Title)
		m.Summary = cmp.Or(m.Summary, b.Summary)
		m.ISBN10 = cmp.Or(m.ISBN10, b.ISBN10)
		m.ISBN13 = cmp.Or(m.ISBN13, b.ISBN13)
		m.Language = cmp.Or(m.Language, b.Language)
		m.Publisher = cmp.Or(m.Publisher, b.Publisher)
		m.CoverURL = cmp.Or(m.CoverURL, b.CoverURL)
		if m.SeriesName == "" && b.SeriesName != "" {
			m.SeriesName, m.SeriesNumber = b.SeriesName, b.SeriesNumber
		} else if m.SeriesNumber == 0 && b.SeriesName != "" && strings.EqualFold(m.SeriesName, b.SeriesName) {
			m.SeriesNumber = b.SeriesNumber
		}
		m.Authors = orSlice(m.Authors, b.Authors)
		m.Translators = orSlice(m.Translators, b.Translators)
		m.Narrators = orSlice(m.Narrators, b.Narrators)
		m.Tags = orSlice(m.Tags, b.Tags)
		if m.PageCount < minPageCount && b.PageCount > m.PageCount {
			m.PageCount = b.PageCount
		}
	}
	for _, b := range answers {
		switch {
		case b.PublishDate == "":
		case date == "":
			date = b.PublishDate
		case len(b.PublishDate) > len(date) && year(b.PublishDate) == year(date):
			date = b.PublishDate
		}
	}
	m.PublishDate = date
	return &m
}

func orSlice[T any](a, b []T) []T {
	if len(a) > 0 {
		return a
	}
	return b
}

func year(date string) string { return date[:min(4, len(date))] }
