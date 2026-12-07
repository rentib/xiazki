// Package locales holds the app's user-facing text: the Messages schema and
// one value of it per language.
package locales

// All lists every supported language. English is first: it is the default
// and must fill every field; the others fall back to it for what they omit.
var All = []*Messages{&en}

// Messages holds every user-facing string the app shows. Code reads text only
// through these fields, via i18n.T.
type Messages struct {
	Lang string // BCP 47 tag, e.g. "en"

	Layout Layout
}

type Layout struct {
	Books       string
	AddBook     string
	Profile     string
	BackToBooks string
}
