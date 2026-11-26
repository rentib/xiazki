package model

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
	"golang.org/x/crypto/bcrypt"
)

// SchemaVersion must be bumped whenever any model below changes. A database
// with a different version is refused at startup (there are no migrations).
const SchemaVersion = 4

// Models lists every table, in creation order (referenced tables first).
var Models = []any{
	(*User)(nil),
	(*Session)(nil),
	(*Book)(nil),
	(*Person)(nil),
	(*PersonAlias)(nil),
	(*Credit)(nil),
	(*Tag)(nil),
	(*BookTag)(nil),
	(*Review)(nil),
	(*Event)(nil),
	(*ToRead)(nil),
	(*Quote)(nil),
}

type Timestamps struct {
	CreatedAt time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

// ---- users & sessions ----

type Role string

const (
	RoleUser  Role = "user"
	RoleAdmin Role = "admin"
)

type User struct {
	bun.BaseModel `bun:"table:users"`

	ID       uuid.UUID `bun:"id,pk,type:uuid"`
	Username string    `bun:"username,notnull,unique"`
	Password string    `bun:"password,notnull"`
	Role     Role      `bun:"role,notnull,default:'user'"`
	Disabled bool      `bun:"disabled,notnull,default:false"`
	Palette  string    `bun:"palette,notnull,default:'gruvbox'"`
	Mode     string    `bun:"mode,notnull,default:'auto'"`
	Timestamps
}

func (u *User) IsAdmin() bool { return u.Role == RoleAdmin }

// Color themes: a palette plus a light/dark mode ("auto" follows the OS).
var (
	Palettes = []string{"gruvbox", "plain"}
	Modes    = []string{"auto", "light", "dark"}
)

func ValidTheme(palette, mode string) bool {
	return slices.Contains(Palettes, palette) && slices.Contains(Modes, mode)
}

func (u *User) SetPassword(password string) error {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	u.Password = string(hashed)
	return nil
}

func (u *User) CheckPassword(password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password)) == nil
}

// Session is a server-side login session. The cookie carries a random token;
// only its SHA-256 is stored.
type Session struct {
	bun.BaseModel `bun:"table:sessions"`

	IDHash    []byte    `bun:"id_hash,pk"`
	UserID    uuid.UUID `bun:"user_id,notnull,type:uuid"`
	User      *User     `bun:"rel:belongs-to,join:user_id=id,on_delete:CASCADE"`
	ExpiresAt time.Time `bun:"expires_at,notnull"`
	CreatedAt time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
}

// ---- books ----

type Book struct {
	bun.BaseModel `bun:"table:books"`

	ID           int64  `bun:"id,pk,autoincrement"`
	Title        string `bun:"title,notnull"`
	Summary      string `bun:"summary,nullzero"`
	ISBN10       string `bun:"isbn10,nullzero,unique"`
	ISBN13       string `bun:"isbn13,nullzero,unique"`
	Language     string `bun:"language,nullzero"`
	Publisher    string `bun:"publisher,nullzero"`
	PublishDate  string `bun:"publish_date,nullzero"` // YYYY, YYYY-MM or YYYY-MM-DD
	PageCount    int64  `bun:"page_count,nullzero"`
	SeriesName   string `bun:"series_name,nullzero"`
	SeriesNumber int64  `bun:"series_number,nullzero"`
	Cover        string `bun:"cover,nullzero"` // file name in the cover store
	CoverURL     string `bun:"-"`              // remote cover, set by fetchers for autofill
	Timestamps

	Credits []*Credit `bun:"rel:has-many,join:id=book_id"`
	Tags    []*Tag    `bun:"m2m:book_tags,join:Book=Tag"`
	Events  []*Event  `bun:"rel:has-many,join:id=book_id"`
	ToRead  []*ToRead `bun:"rel:has-many,join:id=book_id"`

	// Filled from Credits by SplitCredits; turned into Credits by JoinCredits.
	Authors     []*Person `bun:"-"`
	Translators []*Person `bun:"-"`
	Narrators   []*Person `bun:"-"`
}

func (b *Book) roles() map[CreditRole]*[]*Person {
	return map[CreditRole]*[]*Person{
		CreditAuthor:     &b.Authors,
		CreditTranslator: &b.Translators,
		CreditNarrator:   &b.Narrators,
	}
}

// SplitCredits fills Authors/Translators/Narrators from loaded Credits.
func (b *Book) SplitCredits() {
	roles := b.roles()
	for _, c := range b.Credits {
		if dst, ok := roles[c.Role]; ok && c.Person != nil {
			*dst = append(*dst, c.Person)
		}
	}
}

// JoinCredits builds Credits from Authors/Translators/Narrators.
func (b *Book) JoinCredits() {
	b.Credits = nil
	for role, people := range b.roles() {
		for i, p := range *people {
			b.Credits = append(b.Credits, &Credit{BookID: b.ID, Role: role, Position: i, Person: p})
		}
	}
}

// IsToRead reports whether the (loaded) user has the book on their to-read
// shelf.
func (b *Book) IsToRead() bool {
	return len(b.ToRead) > 0
}

// CoverSrc is the URL to display the book's cover.
func (b *Book) CoverSrc() string {
	if b.Cover == "" {
		return "/static/img/cover.jpeg"
	}
	return "/covers/" + b.Cover
}

// PublishDateDisplay renders a partial date ("2006", "Jan 2006", "Jan 2, 2006").
func (b *Book) PublishDateDisplay() string {
	for _, f := range [][2]string{{"2006-01-02", "January 2, 2006"}, {"2006-01", "January 2006"}, {"2006", "2006"}} {
		if t, err := time.Parse(f[0], b.PublishDate); err == nil {
			return t.Format(f[1])
		}
	}
	return b.PublishDate
}

// ---- people & tags ----

type CreditRole string

const (
	CreditAuthor     CreditRole = "author"
	CreditTranslator CreditRole = "translator"
	CreditNarrator   CreditRole = "narrator"
)

type Person struct {
	bun.BaseModel `bun:"table:people"`

	ID    int64  `bun:"id,pk,autoincrement"`
	Name  string `bun:"name,notnull,unique"`
	OLKey string `bun:"ol_key,nullzero,unique"` // OpenLibrary author key
	Bio   string `bun:"bio,nullzero"`
	Timestamps

	Credits []*Credit `bun:"rel:has-many,join:id=person_id"`
}

// PersonAlias maps an alternative spelling to a person (e.g. after a merge).
type PersonAlias struct {
	bun.BaseModel `bun:"table:person_aliases"`

	Name     string  `bun:"name,pk"`
	PersonID int64   `bun:"person_id,notnull"`
	Person   *Person `bun:"rel:belongs-to,join:person_id=id,on_delete:CASCADE"`
}

// Credit links a person to a book in a role (book_people).
type Credit struct {
	bun.BaseModel `bun:"table:book_people"`

	BookID   int64      `bun:"book_id,pk"`
	PersonID int64      `bun:"person_id,pk"`
	Role     CreditRole `bun:"role,pk"`
	Position int        `bun:"position,notnull,default:0"`
	Book     *Book      `bun:"rel:belongs-to,join:book_id=id,on_delete:CASCADE"`
	Person   *Person    `bun:"rel:belongs-to,join:person_id=id,on_delete:CASCADE"`
}

// ForeignKeys declares Credit's FKs explicitly: bun skips FKs on primary-key
// columns of tables it doesn't use as an m2m junction.
func (*Credit) ForeignKeys() []string {
	return []string{
		`("book_id") REFERENCES "books" ("id") ON DELETE CASCADE`,
		`("person_id") REFERENCES "people" ("id") ON DELETE CASCADE`,
	}
}

type Tag struct {
	bun.BaseModel `bun:"table:tags"`

	ID   int64  `bun:"id,pk,autoincrement"`
	Name string `bun:"name,notnull,unique"`
	Timestamps

	Books []*Book `bun:"m2m:book_tags,join:Tag=Book"`
}

type BookTag struct {
	bun.BaseModel `bun:"table:book_tags"`

	BookID int64 `bun:"book_id,pk"`
	TagID  int64 `bun:"tag_id,pk"`
	Book   *Book `bun:"rel:belongs-to,join:book_id=id,on_delete:CASCADE"`
	Tag    *Tag  `bun:"rel:belongs-to,join:tag_id=id,on_delete:CASCADE"`
}

// ---- per-user data ----

type Review struct {
	bun.BaseModel `bun:"table:reviews"`

	ID      int64     `bun:"id,pk,autoincrement"`
	Rating  int64     `bun:"rating,nullzero"` // 1-10, NULL = unrated
	Opinion string    `bun:"opinion,nullzero"`
	UserID  uuid.UUID `bun:"user_id,notnull,type:uuid,unique:user_book"`
	BookID  int64     `bun:"book_id,notnull,unique:user_book"`
	User    *User     `bun:"rel:belongs-to,join:user_id=id,on_delete:CASCADE"`
	Book    *Book     `bun:"rel:belongs-to,join:book_id=id,on_delete:CASCADE"`
	Timestamps
}

type ReviewStats struct {
	UserRating    int64            `bun:"user_rating"`
	AverageRating float64          `bun:"average_rating"`
	RatingsCount  int64            `bun:"ratings_count"`
	OpinionsCount int64            `bun:"opinions_count"`
	RatingsSpread map[string]int64 `bun:"ratings_spread,type:jsonb,json_use_number"`
}

type EventType string

const (
	EventFinished EventType = "finished"
	EventReading  EventType = "reading"
	EventDropped  EventType = "dropped"
)

func (t EventType) Valid() bool {
	return t == EventFinished || t == EventReading || t == EventDropped
}

type Event struct {
	bun.BaseModel `bun:"table:events"`

	ID     int64     `bun:"id,pk,autoincrement"`
	Type   EventType `bun:"type,notnull"`
	Date   time.Time `bun:"date,notnull"`
	UserID uuid.UUID `bun:"user_id,notnull,type:uuid"`
	BookID int64     `bun:"book_id,notnull"`
	User   *User     `bun:"rel:belongs-to,join:user_id=id,on_delete:CASCADE"`
	Book   *Book     `bun:"rel:belongs-to,join:book_id=id,on_delete:CASCADE"`
	Timestamps
}

// ToRead puts a book on a user's to-read shelf.
type ToRead struct {
	bun.BaseModel `bun:"table:to_read"`

	UserID    uuid.UUID `bun:"user_id,pk,type:uuid"`
	BookID    int64     `bun:"book_id,pk"`
	CreatedAt time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	User      *User     `bun:"rel:belongs-to,join:user_id=id,on_delete:CASCADE"`
	Book      *Book     `bun:"rel:belongs-to,join:book_id=id,on_delete:CASCADE"`
}

// ForeignKeys: see Credit.ForeignKeys.
func (*ToRead) ForeignKeys() []string {
	return []string{
		`("user_id") REFERENCES "users" ("id") ON DELETE CASCADE`,
		`("book_id") REFERENCES "books" ("id") ON DELETE CASCADE`,
	}
}

type Quote struct {
	bun.BaseModel `bun:"table:quotes"`

	ID     int64     `bun:"id,pk,autoincrement"`
	Quote  string    `bun:"quote,notnull"`
	UserID uuid.UUID `bun:"user_id,notnull,type:uuid"`
	BookID int64     `bun:"book_id,notnull"`
	User   *User     `bun:"rel:belongs-to,join:user_id=id,on_delete:CASCADE"`
	Book   *Book     `bun:"rel:belongs-to,join:book_id=id,on_delete:CASCADE"`
	Timestamps
}

// ---- helpers ----

// Names joins people's names with ", ".
func Names[T interface{ GetName() string }](xs []T) string {
	names := make([]string, len(xs))
	for i, x := range xs {
		names[i] = x.GetName()
	}
	return strings.Join(names, ", ")
}

func (p *Person) GetName() string { return p.Name }
func (t *Tag) GetName() string    { return t.Name }

// SplitNames parses a comma separated list, trimming and dropping blanks/dupes.
func SplitNames(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, n := range strings.Split(s, ",") {
		n = strings.Join(strings.Fields(n), " ")
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// NormalizeDate converts common date spellings to YYYY, YYYY-MM or YYYY-MM-DD.
// Unrecognised input is returned trimmed.
func NormalizeDate(s string) string {
	s = strings.TrimSpace(s)
	layouts := []struct{ in, out string }{
		{"2006-01-02", "2006-01-02"}, {"2006-01", "2006-01"}, {"2006", "2006"},
		{"Jan 2, 2006", "2006-01-02"}, {"January 2, 2006", "2006-01-02"},
		{"2 Jan 2006", "2006-01-02"}, {"2 January 2006", "2006-01-02"},
		{"Jan 2006", "2006-01"}, {"January 2006", "2006-01"},
		{"01/02/2006", "2006-01-02"}, {"2006/01/02", "2006-01-02"},
	}
	for _, l := range layouts {
		if t, err := time.Parse(l.in, s); err == nil {
			return t.Format(l.out)
		}
	}
	return s
}

// PeopleFromNames builds unsaved Person values from a comma separated list.
func PeopleFromNames(s string) []*Person {
	var out []*Person
	for _, n := range SplitNames(s) {
		out = append(out, &Person{Name: n})
	}
	return out
}

// TagsFromNames builds unsaved Tag values from a comma separated list.
func TagsFromNames(s string) []*Tag {
	var out []*Tag
	for _, n := range SplitNames(s) {
		out = append(out, &Tag{Name: n})
	}
	return out
}

var usernameRe = regexp.MustCompile(`^[\p{L}\p{N}_.-]{3,30}$`)

// ValidateUsername returns a user-facing error message, or "" if valid.
func ValidateUsername(s string) string {
	if !usernameRe.MatchString(s) {
		return "Username must be 3-30 letters, digits, '_', '.' or '-'"
	}
	return ""
}

// ValidatePassword returns a user-facing error message, or "" if valid.
// bcrypt only accepts up to 72 bytes.
func ValidatePassword(s string) string {
	switch {
	case len(s) < 8:
		return "Password must be at least 8 characters"
	case len(s) > 72:
		return "Password must be at most 72 bytes"
	}
	return ""
}
