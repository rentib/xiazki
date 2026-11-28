package query

import (
	"slices"
	"testing"
)

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		q    string
		text string
		tags []string
	}{
		{"", "", nil},
		{"   ", "", nil},
		{"dune", "dune", nil},
		{"  frank   herbert ", "frank herbert", nil},
		{"tag:sci-fi", "", []string{"sci-fi"}},
		{"TAG:Classic", "", []string{"Classic"}},
		{"jane tag:sci-fi austen", "jane austen", []string{"sci-fi"}},
		{"tag:a tag:b", "", []string{"a", "b"}},
		{`tag:"magic realism" x`, "x", []string{"magic realism"}},
		{`tag:"unterminated quote`, "", []string{"unterminated quote"}},
		{`tag:"" tag: x`, "x", nil},
		{"tagged", "tagged", nil},
		{"x:tag:y", "x:tag:y", nil},
	} {
		text, tags := Parse(tc.q)
		if text != tc.text || !slices.Equal(tags, tc.tags) {
			t.Errorf("Parse(%q) = %q, %q; want %q, %q", tc.q, text, tags, tc.text, tc.tags)
		}
	}
}

func TestTagTerm(t *testing.T) {
	for name, want := range map[string]string{
		"fiction":         "tag:fiction",
		"science fiction": `tag:"science fiction"`,
	} {
		if got := TagTerm(name); got != want {
			t.Errorf("TagTerm(%q) = %q, want %q", name, got, want)
		}
		if _, tags := Parse(want); !slices.Equal(tags, []string{name}) {
			t.Errorf("Parse(TagTerm(%q)) = %q", name, tags)
		}
	}
}
