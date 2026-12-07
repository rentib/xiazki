// Package i18n picks the language for a request and serves its text (see locales).
package i18n

import (
	"context"
	"reflect"

	"xiazki/internal/i18n/locales"

	"golang.org/x/text/language"
)

var languages = locales.All

var matcher language.Matcher

func init() {
	tags := make([]language.Tag, len(languages))
	for i, m := range languages {
		fill(reflect.ValueOf(m).Elem(), reflect.ValueOf(languages[0]).Elem())
		tags[i] = language.MustParse(m.Lang)
	}
	matcher = language.NewMatcher(tags)
}

// fill copies src's text into dst's empty strings and nil funcs.
func fill(dst, src reflect.Value) {
	switch dst.Kind() {
	case reflect.Struct:
		for i := range dst.NumField() {
			fill(dst.Field(i), src.Field(i))
		}
	case reflect.String:
		if dst.String() == "" {
			dst.Set(src)
		}
	case reflect.Func:
		if dst.IsNil() {
			dst.Set(src)
		}
	}
}

// Languages lists the supported languages, the default first.
func Languages() []*locales.Messages { return languages }

// Supported reports whether tag is exactly one of the languages' tags.
func Supported(tag string) bool {
	for _, m := range languages {
		if m.Lang == tag {
			return true
		}
	}
	return false
}

// Match picks the best supported language for an Accept-Language header,
// falling back to the default.
func Match(acceptLanguage string) *locales.Messages {
	tags, _, _ := language.ParseAcceptLanguage(acceptLanguage)
	_, i, _ := matcher.Match(tags...)
	return languages[i]
}

type ctxKey struct{}

// WithLang stores the language to render text in.
func WithLang(ctx context.Context, m *locales.Messages) context.Context {
	return context.WithValue(ctx, ctxKey{}, m)
}

// T returns the text in ctx's language, or the default language.
func T(ctx context.Context) *locales.Messages {
	if m, ok := ctx.Value(ctxKey{}).(*locales.Messages); ok {
		return m
	}
	return languages[0]
}
