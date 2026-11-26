package main

import (
	"slices"
	"strings"
	"testing"
)

func TestParseISBNs(t *testing.T) {
	got, err := ParseISBNs("# classics\n978-0-14-044926-6\n\n  9780060652951  # Lewis\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"9780140449266", "9780060652951"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseISBNsInvalid(t *testing.T) {
	_, err := ParseISBNs("9780140449266\nnot-an-isbn\n")
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("want error naming line 2, got %v", err)
	}
}

func TestEmbeddedList(t *testing.T) {
	got, err := ParseISBNs(isbnList)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 31 {
		t.Fatalf("got %d ISBNs, want 31", len(got))
	}
	seen := map[string]bool{}
	for _, isbn := range got {
		if seen[isbn] {
			t.Fatalf("duplicate %s", isbn)
		}
		seen[isbn] = true
	}
}
