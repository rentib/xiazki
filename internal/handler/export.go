package handler

import (
	"cmp"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"time"

	"xiazki/internal/database"
	"xiazki/internal/model"
	"xiazki/web/template/add_book"

	"github.com/labstack/echo/v5"
)

// exportColumns is the header of an exported reading history, in the format
// parseImportCSV reads, so an export can be imported again. Covers are left
// out: their URLs only work when signed in here.
var exportColumns = []string{
	"isbn", "title", "authors", "translators", "narrators", "tags", "summary",
	"language", "publish_date", "publisher", "page_count", "series_name", "series_number",
	"start_date", "finish_date", "drop_date", "to_read", "rating", "review",
}

// writeExportCSV writes one row per book: its details, and the dates and
// to-read shelf, rating and review of the user the books' events, shelf and
// reviews were loaded for.
func writeExportCSV(w io.Writer, books []*model.Book) error {
	cw := csv.NewWriter(w)
	if err := cw.Write(exportColumns); err != nil {
		return err
	}
	for _, b := range books {
		v := add_book.BookToBookFormValues(*b)
		var rating, opinion string
		if len(b.Reviews) > 0 {
			if r := b.Reviews[0]; r.Rating > 0 {
				rating = strconv.FormatInt(r.Rating, 10)
			}
			opinion = b.Reviews[0].Opinion
		}
		dates := map[model.EventType]string{}
		for _, e := range b.Events {
			dates[e.Type] = e.Date.Format(dateLayout)
		}
		err := cw.Write([]string{
			cmp.Or(b.ISBN13, b.ISBN10), v.Title, v.Authors, v.Translators, v.Narrators, v.Tags, v.Summary,
			v.Language, v.PublishDate, v.Publisher, v.PageCount, v.SeriesName, v.SeriesNumber,
			dates[model.EventReading], dates[model.EventFinished], dates[model.EventDropped],
			strconv.FormatBool(len(b.ToRead) > 0), rating, opinion,
		})
		if err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// GetProfileExport downloads the user's reading history as a CSV that
// PostProfileImport accepts.
func (h *Handler) GetProfileExport(c *echo.Context) error {
	user := currentUser(c)
	books, err := h.db.ListBooks(c.Request().Context(), user.ID, database.History(user.ID))
	if err != nil {
		return err
	}
	name := fmt.Sprintf("xiazki-%s-%s.csv", user.Username, time.Now().Format(dateLayout))
	c.Response().Header().Set(echo.HeaderContentType, "text/csv; charset=utf-8")
	c.Response().Header().Set(echo.HeaderContentDisposition, fmt.Sprintf("attachment; filename=%q", name))
	return writeExportCSV(c.Response(), books)
}
