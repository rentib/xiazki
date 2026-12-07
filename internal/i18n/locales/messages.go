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

	Layout     Layout
	Components Components
	Books      Books
	Book       Book
}

type Layout struct {
	Books       string
	AddBook     string
	Profile     string
	BackToBooks string
}

// Components is text in shared UI pieces (web/template/components).
type Components struct {
	Cancel  string
	NoBooks string
	ToRead  string // badge on a book on the to-read shelf
	Event   Events
}

// Events names the event types.
type Events struct {
	Finished string
	Reading  string
	Dropped  string
}

// Books is the book list and its search.
type Books struct {
	Title      string
	SearchHint string // placeholder
	Search     string // search field label
	Filter     string // filter button label
	Status     string
	AllBooks   string
	Reading    string
	Finished   string
	Dropped    string
	ToRead     string
	Unread     string
}

// Book is the book page and its add-event modal.
type Book struct {
	Authors     string
	Publisher   string
	ISBN        string
	Pages       string
	Published   string
	Series      string
	Language    string
	Summary     string
	ShowMore    string
	ShowLess    string
	Translators string
	Narrators   string
	Tags        string

	Events             string
	DeleteEvent        string // button label
	ConfirmDeleteEvent string

	AddEvent      string
	AddEventHint  string // button tooltip
	Edit          string
	EditHint      string
	Delete        string
	DeleteHint    string
	ConfirmDelete string
	ToRead        string
	ToReadHint    string
	OnShelf       string
	OnShelfHint   string
	NoRatings     string
	Reviews       func(n int64) string
	Ratings       func(n int64) string
	YourRating    string

	Date             string // add-event modal
	UnknownEventType string
	InvalidDate      string
}
