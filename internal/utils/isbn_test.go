package utils

import "testing"

func TestISBNPair(t *testing.T) {
	for _, tc := range []struct{ in, ten, thirteen string }{
		{"0441013597", "0441013597", "9780441013593"},
		{"9780441013593", "0441013597", "9780441013593"},
		{"080442957X", "080442957X", "9780804429573"},
		{"9780804429573", "080442957X", "9780804429573"},
		{"9791032305690", "", "9791032305690"},
		{"123", "", ""},
	} {
		ten, thirteen := ISBNPair(tc.in)
		if ten != tc.ten || thirteen != tc.thirteen {
			t.Errorf("ISBNPair(%q) = %q, %q; want %q, %q", tc.in, ten, thirteen, tc.ten, tc.thirteen)
		}
	}
}

func TestStringToISBN(t *testing.T) {
	if got, err := StringToISBN(" 978-0-441-01359-3 "); err != nil || got != "9780441013593" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := StringToISBN("9780441013594"); err == nil {
		t.Error("bad checksum accepted")
	}
}
