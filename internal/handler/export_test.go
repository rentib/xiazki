package handler

import (
	"bytes"
	"context"
	"encoding/csv"
	"slices"
	"strings"
	"testing"
	"time"

	"xiazki/internal/database"
	"xiazki/internal/model"

	"github.com/google/uuid"
)

// The export writes every column the import reads, except cover_url.
func TestExportColumnsImportable(t *testing.T) {
	var read []string
	// a valid row, so parsing reaches the dates and to_read
	parseImportRow(1, func(c string) string {
		read = append(read, c)
		if c == "isbn" {
			return "9780306406157"
		}
		return ""
	})
	for _, c := range exportColumns {
		if !slices.Contains(read, c) {
			t.Errorf("exported column %q isn't imported", c)
		}
	}
	for _, c := range read {
		if c != "cover_url" && !slices.Contains(exportColumns, c) {
			t.Errorf("imported column %q isn't exported", c)
		}
	}
}

func TestWriteExportCSV(t *testing.T) {
	day := func(s string) time.Time { return must(time.Parse(dateLayout, s)) }
	ev := func(typ model.EventType, date string) *model.Event { return &model.Event{Type: typ, Date: day(date)} }
	books := []*model.Book{
		{Title: `Dune, "the" novel`, ISBN10: "0441172717", ISBN13: "9780441172719", PageCount: 412,
			Authors: model.PeopleFromNames("Frank Herbert"), Tags: model.TagsFromNames("sf, classic"),
			Events: []*model.Event{ev(model.EventReading, "2023-01-02"), ev(model.EventFinished, "2023-01-15")}},
		{Title: "Reading", ISBN10: "0765326353", Authors: model.PeopleFromNames("A"),
			Events: []*model.Event{ev(model.EventReading, "2024-03-01")}},
		{Title: "Notes", Authors: model.PeopleFromNames("Ann, Bob"),
			Events: []*model.Event{ev(model.EventReading, "2021-06-01"), ev(model.EventDropped, "2021-07-01")}},
		{Title: "Later", ISBN13: "9780306406157", Authors: model.PeopleFromNames("C"), SeriesName: "S", SeriesNumber: 2,
			ToRead: []*model.ToRead{{}}},
	}
	var buf bytes.Buffer
	if err := writeExportCSV(&buf, books); err != nil {
		t.Fatal(err)
	}
	recs := must(csv.NewReader(bytes.NewReader(buf.Bytes())).ReadAll())
	if len(recs) != 5 || !slices.Equal(recs[0], exportColumns) {
		t.Fatalf("got %d records, header %q", len(recs), recs[0])
	}

	rows, errs := parseImportCSV(&buf)
	if len(errs) > 0 || len(rows) != len(books) {
		t.Fatalf("re-import: %d rows, errs %q", len(rows), errs)
	}
	want := []importLine{
		{ISBN: "9780441172719", Start: day("2023-01-02"), Finish: day("2023-01-15")},
		{ISBN: "0765326353", Start: day("2024-03-01")},
		{Start: day("2021-06-01"), Drop: day("2021-07-01")},
		{ISBN: "9780306406157", ToRead: true},
	}
	for i, w := range want {
		g, b := rows[i], books[i]
		if g.Err != "" || g.ISBN != w.ISBN || g.ToRead != w.ToRead ||
			!g.Start.Equal(w.Start) || !g.Finish.Equal(w.Finish) || !g.Drop.Equal(w.Drop) ||
			g.Book.Title != b.Title || g.Book.Authors != model.Names(b.Authors) || g.Book.Tags != model.Names(b.Tags) {
			t.Errorf("row %d: %+v", i, g)
		}
	}
	if rows[0].Book.PageCount != "412" || rows[3].Book.SeriesNumber != "2" {
		t.Errorf("numbers: %q %q", rows[0].Book.PageCount, rows[3].Book.SeriesNumber)
	}
}

func TestHistoryFilter(t *testing.T) {
	ctx := context.Background()
	h, uid := newImportHandler(t)
	other := &model.User{ID: uuid.New(), Username: "o", Password: "x", Role: model.RoleUser}
	must(h.db.NewInsert().Model(other).Exec(ctx))
	add := func(title string) int64 {
		b := &model.Book{Title: title, Authors: model.PeopleFromNames("A"), Tags: model.TagsFromNames("t")}
		if err := h.db.InsertBook(ctx, b); err != nil {
			t.Fatal(err)
		}
		return b.ID
	}
	read, shelved, theirs := add("read"), add("shelved"), add("theirs")
	add("untouched")
	date := time.Date(2023, 1, 2, 0, 0, 0, 0, time.UTC)
	for _, e := range []*model.Event{
		{Type: model.EventReading, Date: date, UserID: uid, BookID: read},
		{Type: model.EventFinished, Date: date, UserID: other.ID, BookID: theirs},
	} {
		if err := h.db.InsertEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.db.SetToRead(ctx, uid, shelved, true); err != nil {
		t.Fatal(err)
	}

	books := must(h.db.ListBooks(ctx, uid, database.History(uid)))
	var titles []string
	for _, b := range books {
		titles = append(titles, b.Title)
		if model.Names(b.Tags) != "t" {
			t.Errorf("%s: tags %q not loaded", b.Title, model.Names(b.Tags))
		}
	}
	slices.Sort(titles)
	if got := strings.Join(titles, ","); got != "read,shelved" {
		t.Errorf("exported %s, want read,shelved", got)
	}
}
