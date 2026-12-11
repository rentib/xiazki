package handler

import (
	"strconv"
	"time"

	"xiazki/internal/i18n"
	"xiazki/internal/stats"
	statspage "xiazki/web/template/stats"

	"github.com/labstack/echo/v5"
)

// GetStats shows the user's reading stats for a period: ?from=&to= (dates,
// inclusive), ?range=all from the first finished book to today, or this year
// by default. A request from the page's own controls (HX-Target "stats")
// gets just the section to swap.
func (h *Handler) GetStats(c *echo.Context) error {
	ctx, user := c.Request().Context(), currentUser(c)
	msgs := i18n.T(ctx)
	t := msgs.Stats

	y, m, d := time.Now().Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	month := today.AddDate(0, 0, 1-d)
	year := time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC)
	periods := []struct {
		label    string
		from, to time.Time
	}{
		{t.ThisMonth, month, month.AddDate(0, 1, -1)},
		{t.ThisYear, year, year.AddDate(1, 0, -1)},
	}

	from, to := periods[1].from, periods[1].to
	all := c.QueryParam("range") == "all"
	if all {
		first, err := h.db.FirstFinish(ctx, user.ID)
		if err != nil {
			return err
		}
		from, to = today, today
		if !first.IsZero() {
			fy, fm, fd := first.UTC().Date()
			from = time.Date(fy, fm, fd, 0, 0, 0, 0, time.UTC)
		}
	} else {
		for param, dst := range map[string]*time.Time{"from": &from, "to": &to} {
			if v := c.QueryParam(param); v != "" {
				parsed, err := time.Parse(time.DateOnly, v)
				if err != nil {
					return echo.ErrBadRequest
				}
				*dst = parsed
			}
		}
	}
	if from.After(to) {
		from, to = to, from
	}

	reads, err := h.db.FinishedReads(ctx, user.ID, from, to)
	if err != nil {
		return err
	}
	sum := stats.Summarize(reads)
	grain, buckets := stats.Buckets(reads, from, to)

	data := statspage.Data{
		From: from, To: to,
		Books: sum.Books, Pages: sum.Pages, NoPages: sum.NoPages,
	}
	for _, p := range periods {
		data.Presets = append(data.Presets, statspage.Preset{
			Label:  p.label,
			URL:    "/stats?from=" + p.from.Format(time.DateOnly) + "&to=" + p.to.Format(time.DateOnly),
			Active: !all && from.Equal(p.from) && to.Equal(p.to),
		})
	}
	data.Presets = append(data.Presets, statspage.Preset{Label: t.AllTime, URL: "/stats?range=all", Active: all})

	for i, b := range buckets {
		label, title := strconv.Itoa(b.Start.Year()), strconv.Itoa(b.Start.Year())
		switch grain {
		case stats.Day:
			label, title = t.DayLabel(b.Start, i == 0 || b.Start.Day() == 1), msgs.Date(b.Start)
		case stats.Month:
			label, title = t.MonthLabel(b.Start, i == 0 || b.Start.Month() == time.January), msgs.Month(b.Start)
		}
		data.Labels = append(data.Labels, label)
		data.Titles = append(data.Titles, title)
		data.BooksPer = append(data.BooksPer, b.Books)
		data.PagesPer = append(data.PagesPer, b.Pages)
	}

	if c.Request().Header.Get("HX-Target") == "stats" {
		return Render(c, statspage.Section(data))
	}
	return Render(c, statspage.Show(data))
}
