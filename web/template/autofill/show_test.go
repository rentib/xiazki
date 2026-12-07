package autofill

import (
	"context"
	"net/url"
	"testing"
)

func TestParse(t *testing.T) {
	tests := []struct {
		query          string
		ok             bool
		err, isbn, enc string
	}{
		{query: "", ok: false}, // modal just opened
		{query: "isbn=&title=&author=", ok: false, err: "Enter an ISBN, or a title and/or author"},
		{query: "isbn=123", ok: false, err: "Invalid ISBN format"},
		{query: "isbn=978-0-441-01359-3&title=x", ok: true, isbn: "9780441013593", enc: "isbn=9780441013593"},
		{query: "isbn=&title=+Ostatnie+%C5%BCyczenie+&author=", ok: true, enc: "title=Ostatnie+%C5%BCyczenie"},
		{query: "author=Sapkowski", ok: true, enc: "author=Sapkowski"},
	}
	for _, tt := range tests {
		q, _ := url.ParseQuery(tt.query)
		v, errs, ok := Parse(context.Background(), q)
		if ok != tt.ok || errs["isbn"] != tt.err || v.ISBN != tt.isbn && tt.isbn != "" {
			t.Errorf("%q: ok=%v errs=%v isbn=%q", tt.query, ok, errs, v.ISBN)
		}
		if ok && v.Query() != tt.enc {
			t.Errorf("%q: Query() = %q, want %q", tt.query, v.Query(), tt.enc)
		}
	}
}
