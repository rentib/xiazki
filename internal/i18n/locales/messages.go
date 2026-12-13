// Package locales holds the app's user-facing text: the Messages schema and
// one value of it per language.
package locales

import "time"

// All lists every supported language. English is first: it is the default
// and must fill every field; the others fall back to it for what they omit.
var All = []*Messages{&en, &pl}

// Messages holds every user-facing string the app shows. Code reads text only
// through these fields, via i18n.T.
type Messages struct {
	Lang string // BCP 47 tag, e.g. "en"
	Name string // the language's own name, e.g. "English"

	Date  func(t time.Time) string // a day, e.g. "January 2, 2006"
	Month func(t time.Time) string // a month, e.g. "January 2006"

	Layout     Layout
	Components Components
	Books      Books
	Book       Book
	AddBook    AddBook
	Autofill   Autofill
	Auth       Auth
	Profile    Profile
	Import     Import
	Admin      Admin
	Reviews    Reviews
	Rename     Rename
	Stats      Stats
}

type Layout struct {
	Books       string
	AddBook     string
	Profile     string
	BackToBooks string
	Status      func(code int) string // an HTTP status, for error pages and toasts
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
	EventConflict    string
}

// AddBook is the add/edit book form.
type AddBook struct {
	AddTitle  string
	EditTitle string
	Autofill  string
	Cancel    string
	Save      string

	Title        string
	Authors      string
	Tags         string
	Translators  string
	Narrators    string
	Summary      string
	ISBN10       string
	ISBN13       string
	Language     string
	Publisher    string
	PublishDate  string
	PageCount    string
	SeriesName   string
	SeriesNumber string

	NamesHint    string // under the people fields
	TagsHint     string
	LanguageHint string // placeholder
	DateHint     string // placeholder

	CurrentCover string // alt text
	RemoveCover  string
	Cover        string
	CoverURLHint string // placeholder
	UploadHint   string // tooltip
	Upload       string

	TitleRequired   string
	AuthorsRequired string
	BadDate         string
	NotPositive     string
	BadISBN10       string
	BadISBN13       string
	BadCover        string
	BadCoverURL     string
	ISBNTaken       string

	CoverNotImage       string
	CoverTooLarge       string
	CoverDownloadFailed string
}

// Autofill is the autofill search modal and its list of matches.
type Autofill struct {
	Title     string
	ISBN      string
	ISBNHint  string // placeholder
	Scan      string // scan button label
	SearchBy  string
	BookTitle string
	Author    string
	Starting  string // camera loading
	StopScan  string
	Cancel    string
	Submit    string

	SelectBook string
	Close      string
	Select     string
	NoMatches  string

	BadISBN string
	Empty   string // submitted with nothing to look up

	CoverOf     func(title string) string // cover alt text
	ISBNOf      func(isbn string) string
	PageCount   func(n int64) string // short, in the compact summary line
	Narrators   string
	Translators string
	Publisher   string
	Published   string
	Language    string
	Pages       string
	ISBN13      string
	ISBN10      string
	Source      string
}

// Auth is the login and register pages.
type Auth struct {
	Login           string // page title
	Register        string // page title and button
	LoginHeading    string
	RegisterHeading string
	ToRegister      string // link from login to register
	ToLogin         string
	FirstUser       string
	SSO             string
	Username        string
	Password        string
	Confirm         string
	SignIn          string

	BadUsername        string
	ShortPassword      string
	LongPassword       string
	Mismatch           string
	UsernameTaken      string
	RegistrationClosed string
	BadLogin           string
	SSOFailed          string
}

// Profile is the profile page: account, appearance and password.
type Profile struct {
	Title      string
	Joined     func(date string) string
	Stats      string // link to the reading stats page
	Admin      string
	SignOut    string
	Appearance string
	Palette    string
	Palettes   Palettes
	Mode       string
	Modes      Modes
	Language   string

	ChangePassword  string
	CurrentPassword string
	NewPassword     string
	ConfirmPassword string
	UpdatePassword  string

	CurrentRequired  string
	CurrentIncorrect string
	ConfirmRequired  string
	Mismatch         string
	PasswordChanged  string // toast
}

// Palettes names the color palettes (model.Palettes).
type Palettes struct {
	Default string
	Gruvbox string
}

// Modes names the light/dark modes (model.Modes).
type Modes struct {
	Auto  string
	Light string
	Dark  string
}

// Import is the profile's CSV import/export card and the import progress.
type Import struct {
	Title  string
	Intro  string
	Format string
	// The CSV columns, in three paragraphs of HTML (<code> marks names).
	FormatColumns string
	FormatDates   string
	FormatRatings string
	Choose        string
	NoFile        string
	Import        string
	Export        string
	Importing     func(n int) string
	Line          func(n int) string
	Imported      func(n int) string
	Warned        func(n int) string
	Failed        func(n int) string
	Again         string
	Outcomes      Outcomes

	// Why a whole file is refused.
	ChooseFile  string
	Empty       string
	NoKeyColumn string
	TooMany     func(max int) string
	NoBooks     string
	Unreadable  string
	BadCSV      func(line int, err error) string
	Expired     string

	// Why a row failed, or a warning about an imported one.
	BadISBN          func(raw string) string
	NeedTitleAuthors string
	BadField         func(column, msg string) string // msg is the book form's
	BadDate          func(column, value string) string
	BadToRead        func(value string) string
	BadRating        func(value string) string
	FinishedDropped  string
	EndBeforeStart   func(column string) string
	ReadingToRead    string
	SameBook         func(line int) string
	RowFailed        string
	NotOnline        string
	NoCover          string
	DatesConflict    string
}

// Outcomes names what importing a row did (profile.ImportOutcome).
type Outcomes struct {
	Added      string
	Existing   string
	NotFound   string
	Incomplete string
	Invalid    string
	Failed     string
}

// Admin is the admin page: the user list and the create-user form.
type Admin struct {
	Title          string
	Users          string
	Username       string
	Role           string
	Joined         string
	RoleUser       string
	RoleAdmin      string
	Enable         string
	Disable        string
	ConfirmDisable func(username string) string
	Created        func(username string) string // toast
	DisableSelf    string
	CreateUser     string
	Password       string
	Create         string
}

// Reviews is a book's reviews page.
type Reviews struct {
	Title       string
	CoverOf     func(title string) string // cover alt text
	NoRatings   string
	Ratings     func(n int64) string
	YourReview  string
	YourRating  string // rating picker label
	OutOf10     func(n int) string
	ReviewHint  string // placeholder
	ReviewLabel string
	Submit      string
	Delete      string // also the confirmation's action
	// The confirmation asked before deleting: the book's title (in italics),
	// then ConfirmBody and ConfirmFinal on lines of their own.
	ConfirmTitle string
	ConfirmBody  string
	ConfirmFinal string
	OtherReviews string
}

// Rename is renaming a person, publisher or series from its page.
type Rename struct {
	Hint     string // rename button title
	Title    string
	Name     string
	Save     string
	Required string // error for an empty name
	// The confirmation asked when another entry has the new name: renaming
	// merges the two for good. The body is the name (in italics) followed by
	// ConfirmExists, then ConfirmMerge and ConfirmFinal on lines of their own.
	ConfirmTitle  string
	ConfirmExists string
	ConfirmMerge  string
	ConfirmFinal  string
	ConfirmAction string
}

// Stats is the reading stats page.
type Stats struct {
	Title     string
	ThisMonth string
	ThisYear  string
	AllTime   string
	From      string
	To        string

	Books     string // chart series and axis name
	Pages     string // chart series and axis name
	BooksRead func(n int64) string
	PagesRead func(n int64) string
	NoPages   func(n int64) string // finished books without a page count
	Empty     string               // no finished books in the period

	// Time axis labels. withMonth/withYear is set on the first label and
	// where the month or year changes.
	DayLabel   func(t time.Time, withMonth bool) string
	MonthLabel func(t time.Time, withYear bool) string
}
