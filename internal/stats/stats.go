// Package stats groups a user's finished books into periods for the reading
// stats page.
package stats

import "time"

// Read is a finished book: the finish date and the book's page count (0 when
// unknown). Its pages count on the finish date.
type Read struct {
	Date  time.Time `bun:"date"`
	Pages int64     `bun:"pages"`
}

// Grain is the length of one bucket on the time axis.
type Grain int

const (
	Day Grain = iota
	Month
	Year
)

// GrainFor picks the grain for the inclusive period from..to: days for about a
// month or two, months for up to two years, years beyond that.
func GrainFor(from, to time.Time) Grain {
	days := int(day(to).Sub(day(from)).Hours()/24) + 1
	switch {
	case days <= 62:
		return Day
	case days <= 731:
		return Month
	default:
		return Year
	}
}

// Bucket is one point on the time axis, starting at Start.
type Bucket struct {
	Start time.Time
	Books int64
	Pages int64
}

// Buckets groups reads into consecutive buckets covering from..to (inclusive),
// at the grain GrainFor picks. Empty buckets are kept, so the axis has no gaps.
// Reads outside the period are ignored.
func Buckets(reads []Read, from, to time.Time) (Grain, []Bucket) {
	g := GrainFor(from, to)
	var out []Bucket
	index := map[time.Time]int{}
	for t := g.trunc(from); !t.After(day(to)); t = g.next(t) {
		index[t] = len(out)
		out = append(out, Bucket{Start: t})
	}
	for _, r := range reads {
		d := day(r.Date)
		if d.Before(day(from)) || d.After(day(to)) {
			continue
		}
		b := &out[index[g.trunc(d)]]
		b.Books++
		b.Pages += r.Pages
	}
	return g, out
}

// Summary is the totals for a period.
type Summary struct {
	Books   int64
	Pages   int64
	NoPages int64 // books without a page count
}

func Summarize(reads []Read) Summary {
	var s Summary
	for _, r := range reads {
		s.Books++
		s.Pages += r.Pages
		if r.Pages == 0 {
			s.NoPages++
		}
	}
	return s
}

// day drops the time of day; dates are compared as UTC calendar days.
func day(t time.Time) time.Time {
	y, m, d := t.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (g Grain) trunc(t time.Time) time.Time {
	t = day(t)
	switch g {
	case Month:
		return t.AddDate(0, 0, 1-t.Day())
	case Year:
		return time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	}
	return t
}

func (g Grain) next(t time.Time) time.Time {
	switch g {
	case Month:
		return t.AddDate(0, 1, 0)
	case Year:
		return t.AddDate(1, 0, 0)
	}
	return t.AddDate(0, 0, 1)
}
