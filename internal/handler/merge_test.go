package handler

import (
	"testing"

	"xiazki/internal/model"
)

func TestEditionKey(t *testing.T) {
	for _, tt := range []struct {
		b    model.Book
		want string
	}{
		{model.Book{ISBN13: "9780441013593"}, "9780441013593"},
		{model.Book{ISBN10: "0441013597"}, "9780441013593"},
		{model.Book{Title: "Dune"}, ""},
	} {
		if got := editionKey(&tt.b); got != tt.want {
			t.Errorf("editionKey(%+v) = %q, want %q", tt.b, got, tt.want)
		}
	}
}

func TestMergeBooks(t *testing.T) {
	tests := []struct {
		name    string
		answers []model.Book
		check   func(*model.Book) bool
	}{
		{"trusted title wins", []model.Book{{Title: "A"}, {Title: "B"}},
			func(b *model.Book) bool { return b.Title == "A" }},
		{"cover from less trusted source", []model.Book{{Title: "A"}, {CoverURL: "http://x/c.jpg"}},
			func(b *model.Book) bool { return b.CoverURL == "http://x/c.jpg" && b.Title == "A" }},
		{"more precise date, same year", []model.Book{{PublishDate: "2020"}, {PublishDate: "2020-05-12"}},
			func(b *model.Book) bool { return b.PublishDate == "2020-05-12" }},
		{"precise date, other year", []model.Book{{PublishDate: "2020"}, {PublishDate: "2019-05-12"}},
			func(b *model.Book) bool { return b.PublishDate == "2020" }},
		{"date from less trusted source", []model.Book{{}, {PublishDate: "2019"}},
			func(b *model.Book) bool { return b.PublishDate == "2019" }},
		{"placeholder page count", []model.Book{{PageCount: 1}, {PageCount: 320}},
			func(b *model.Book) bool { return b.PageCount == 320 }},
		{"trusted page count", []model.Book{{PageCount: 300}, {PageCount: 320}},
			func(b *model.Book) bool { return b.PageCount == 300 }},
		{"series number from same-named series", []model.Book{{SeriesName: "Wiedźmin"}, {SeriesName: "wiedźmin", SeriesNumber: 1}},
			func(b *model.Book) bool { return b.SeriesName == "Wiedźmin" && b.SeriesNumber == 1 }},
		{"series number from other series ignored", []model.Book{{SeriesName: "Wiedźmin"}, {SeriesName: "Saga", SeriesNumber: 3}},
			func(b *model.Book) bool { return b.SeriesName == "Wiedźmin" && b.SeriesNumber == 0 }},
		{"trusted series number kept", []model.Book{{SeriesName: "W", SeriesNumber: 2}, {SeriesName: "W", SeriesNumber: 5}},
			func(b *model.Book) bool { return b.SeriesNumber == 2 }},
		{"nameless series number ignored", []model.Book{{SeriesName: "W"}, {SeriesNumber: 4}},
			func(b *model.Book) bool { return b.SeriesNumber == 0 }},
		{"series number without any series ignored", []model.Book{{}, {SeriesNumber: 4}},
			func(b *model.Book) bool { return b.SeriesName == "" && b.SeriesNumber == 0 }},
		{"authors whole slice", []model.Book{
			{Authors: []*model.Person{{Name: "Frank Herbert"}}},
			{Authors: []*model.Person{{Name: "Herbert, Frank"}}, Narrators: []*model.Person{{Name: "N"}}}},
			func(b *model.Book) bool {
				return len(b.Authors) == 1 && b.Authors[0].Name == "Frank Herbert" && len(b.Narrators) == 1
			}},
	}
	for _, tt := range tests {
		ptrs := make([]*model.Book, len(tt.answers))
		for i := range tt.answers {
			ptrs[i] = &tt.answers[i]
		}
		if got := mergeBooks(ptrs); !tt.check(got) {
			t.Errorf("%s: got %+v", tt.name, got)
		}
	}
}
