package stats

import (
	"testing"
	"time"
)

func d(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestGrainFor(t *testing.T) {
	tests := []struct {
		from, to string
		want     Grain
	}{
		{"2026-02-01", "2026-02-28", Day},
		{"2026-01-01", "2026-03-03", Day},   // 62 days
		{"2026-01-01", "2026-03-04", Month}, // 63 days
		{"2026-01-01", "2026-12-31", Month},
		{"2025-01-01", "2026-12-31", Month}, // 730 days
		{"2024-01-01", "2026-01-01", Year},  // 732 days
		{"2010-05-03", "2026-12-11", Year},
	}
	for _, tt := range tests {
		if got := GrainFor(d(tt.from), d(tt.to)); got != tt.want {
			t.Errorf("GrainFor(%s, %s) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestBuckets(t *testing.T) {
	reads := []Read{
		{Date: d("2026-01-31").Add(23 * time.Hour), Pages: 100},
		{Date: d("2026-02-01"), Pages: 200},
		{Date: d("2026-12-31"), Pages: 0},  // on the last day
		{Date: d("2027-01-01"), Pages: 50}, // after the period
		{Date: d("2025-12-31"), Pages: 50}, // before it
	}

	g, got := Buckets(reads, d("2026-01-01"), d("2026-12-31"))
	if g != Month || len(got) != 12 {
		t.Fatalf("grain %v, %d buckets; want months, 12", g, len(got))
	}
	want := map[int]Bucket{
		0:  {Start: d("2026-01-01"), Books: 1, Pages: 100},
		1:  {Start: d("2026-02-01"), Books: 1, Pages: 200},
		5:  {Start: d("2026-06-01")},
		11: {Start: d("2026-12-01"), Books: 1},
	}
	for i, w := range want {
		if !got[i].Start.Equal(w.Start) || got[i].Books != w.Books || got[i].Pages != w.Pages {
			t.Errorf("bucket %d = %+v, want %+v", i, got[i], w)
		}
	}
}

func TestBucketsDaysAndYears(t *testing.T) {
	_, days := Buckets(nil, d("2026-02-10"), d("2026-02-12"))
	if len(days) != 3 || !days[2].Start.Equal(d("2026-02-12")) {
		t.Errorf("days = %+v", days)
	}

	// A period starting mid-year still gets whole-year buckets.
	reads := []Read{{Date: d("2020-03-01"), Pages: 10}, {Date: d("2023-11-30"), Pages: 5}}
	g, years := Buckets(reads, d("2020-06-15"), d("2023-12-11"))
	if g != Year || len(years) != 4 || !years[0].Start.Equal(d("2020-01-01")) {
		t.Fatalf("grain %v, years = %+v", g, years)
	}
	if years[0].Books != 0 || years[3].Pages != 5 {
		t.Errorf("years = %+v", years)
	}
}

func TestSummarize(t *testing.T) {
	s := Summarize([]Read{{Pages: 100}, {Pages: 0}, {Pages: 250}})
	if s != (Summary{Books: 3, Pages: 350, NoPages: 1}) {
		t.Errorf("Summarize = %+v", s)
	}
}
