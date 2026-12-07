package i18n

import (
	"net/http"
	"reflect"
	"testing"

	"xiazki/internal/i18n/locales"
)

// English fills every field, so every language has text for everything.
func TestDefaultComplete(t *testing.T) {
	var walk func(v reflect.Value, path string)
	walk = func(v reflect.Value, path string) {
		switch v.Kind() {
		case reflect.Struct:
			for i := range v.NumField() {
				walk(v.Field(i), path+"."+v.Type().Field(i).Name)
			}
		case reflect.String:
			if v.String() == "" {
				t.Errorf("en: %s is empty", path)
			}
		case reflect.Func:
			if v.IsNil() {
				t.Errorf("en: %s is nil", path)
			}
		}
	}
	walk(reflect.ValueOf(*languages[0]), "")
}

func TestFill(t *testing.T) {
	pl := locales.Messages{Lang: "pl", Layout: locales.Layout{Books: "Książki"}}
	fill(reflect.ValueOf(&pl).Elem(), reflect.ValueOf(languages[0]).Elem())
	if pl.Lang != "pl" || pl.Layout.Books != "Książki" || pl.Layout.AddBook != languages[0].Layout.AddBook {
		t.Errorf("pl = %+v, want Books kept and AddBook from en", pl)
	}
}

func TestFillFunc(t *testing.T) {
	type msgs struct{ N func(int) string }
	en := msgs{N: func(int) string { return "en" }}
	var pl msgs
	fill(reflect.ValueOf(&pl).Elem(), reflect.ValueOf(en))
	if pl.N == nil || pl.N(1) != "en" {
		t.Error("nil func not filled from en")
	}
}

func TestMatch(t *testing.T) {
	for _, header := range []string{"", "en-US,en;q=0.9", "xx", "de-DE;q=0.8"} {
		if got := Match(header); got != languages[0] {
			t.Errorf("Match(%q) = %s, want en", header, got.Lang)
		}
	}
}

func TestSupported(t *testing.T) {
	if !Supported("en") || Supported("xx") || Supported("") {
		t.Error("Supported: want only en")
	}
}

func TestStatus(t *testing.T) {
	for code, want := range map[int]string{
		http.StatusNotFound:            "Not found",
		http.StatusTooManyRequests:     "Too many requests",
		http.StatusInternalServerError: "Something went wrong",
		999:                            "Something went wrong",
	} {
		if got := languages[0].Layout.Status(code); got != want {
			t.Errorf("Status(%d) = %q, want %q", code, got, want)
		}
	}
}
