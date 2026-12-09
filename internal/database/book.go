package database

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"xiazki/internal/model"
	"xiazki/internal/query"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// mine narrows a relation to the given user's rows.
func mine(userID uuid.UUID) func(*bun.SelectQuery) *bun.SelectQuery {
	return func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("user_id = ?", userID)
	}
}

// eventOrder sorts a book's events: reading < dropped < finished, then by date.
func eventOrder(userID uuid.UUID) func(*bun.SelectQuery) *bun.SelectQuery {
	return func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Apply(mine(userID)).
			OrderExpr("CASE type WHEN ? THEN 3 WHEN ? THEN 2 WHEN ? THEN 1 ELSE 0 END, date",
				model.EventFinished, model.EventDropped, model.EventReading)
	}
}

func creditOrder(q *bun.SelectQuery) *bun.SelectQuery {
	return q.Order("credit.position")
}

// BookFilter narrows ListBooks. Query is parsed by query.Parse: its free text
// matches title, series, ISBN or a credited person's name, and each tag:name
// term keeps only books carrying that tag (case-insensitive, all must match).
// Status is one of BookStatuses (else ignored).
type BookFilter struct {
	Query  string
	Status string
}

// BookStatuses are the values BookFilter.Status understands. A book's status
// is its "latest" event in eventOrder (finished > dropped > reading).
var BookStatuses = []string{"reading", "finished", "dropped", "to_read", "unread"}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Apply returns a ListBooks filter for the given user's view.
func (f BookFilter) Apply(userID uuid.UUID) func(*bun.SelectQuery) *bun.SelectQuery {
	return func(q *bun.SelectQuery) *bun.SelectQuery {
		text, tags := query.Parse(f.Query)
		if text != "" {
			like := "%" + likeEscaper.Replace(text) + "%"
			q = q.WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
				return q.Where(`book.title LIKE ? ESCAPE '\'`, like).
					WhereOr(`book.series_id IN (SELECT id FROM series WHERE name LIKE ? ESCAPE '\')`, like).
					WhereOr("book.isbn10 = ? OR book.isbn13 = ?", text, text).
					WhereOr(`EXISTS (SELECT 1 FROM book_people AS bp JOIN people AS p ON p.id = bp.person_id
						WHERE bp.book_id = book.id AND p.name LIKE ? ESCAPE '\')`, like)
			})
		}
		for _, tag := range tags {
			q = q.Where(`EXISTS (SELECT 1 FROM book_tags AS bt JOIN tags AS t ON t.id = bt.tag_id
				WHERE bt.book_id = book.id AND t.name = ? COLLATE NOCASE)`, tag)
		}
		ev := func(not bool, types ...model.EventType) (string, []any) {
			cond := "EXISTS (SELECT 1 FROM events AS e WHERE e.book_id = book.id AND e.user_id = ? AND e.type IN (?))"
			if not {
				cond = "NOT " + cond
			}
			return cond, []any{userID, bun.In(types)}
		}
		where := func(cond string, args []any) { q = q.Where(cond, args...) }
		switch f.Status {
		case "finished":
			where(ev(false, model.EventFinished))
		case "dropped":
			where(ev(false, model.EventDropped))
			where(ev(true, model.EventFinished))
		case "reading":
			where(ev(false, model.EventReading))
			where(ev(true, model.EventFinished, model.EventDropped))
		case "unread":
			where(ev(true, model.EventReading, model.EventFinished, model.EventDropped))
		case "to_read":
			q = q.Where("EXISTS (SELECT 1 FROM to_read AS tr WHERE tr.book_id = book.id AND tr.user_id = ?)", userID)
		}
		return q
	}
}

// History is a ListBooks filter for an export of the user's reading history:
// only books with the user's events or review, or on their to-read shelf,
// with tags and the user's review.
func History(userID uuid.UUID) func(*bun.SelectQuery) *bun.SelectQuery {
	return func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Relation("Tags").Relation("Reviews", mine(userID)).
			WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
				return q.
					Where("EXISTS (SELECT 1 FROM events AS e WHERE e.book_id = book.id AND e.user_id = ?)", userID).
					WhereOr("EXISTS (SELECT 1 FROM to_read AS tr WHERE tr.book_id = book.id AND tr.user_id = ?)", userID).
					WhereOr("EXISTS (SELECT 1 FROM reviews AS r WHERE r.book_id = book.id AND r.user_id = ?)", userID)
			})
	}
}

// bookOrder sorts books for the user: by status (reading, finished, to read,
// unread, dropped; a book's status is its latest event in eventOrder), then
// the latest end (finish or drop) date, then the latest start date, newest
// first, then by title. The user's events are aggregated in one pass over the
// events_user_book index, already grouped by book.
func bookOrder(userID uuid.UUID) func(*bun.SelectQuery) *bun.SelectQuery {
	return func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.
			Join(`LEFT JOIN (SELECT book_id,
					MAX(type = ?) AS finished, MAX(type = ?) AS dropped, MAX(type = ?) AS reading,
					MAX(CASE WHEN type <> ? THEN date END) AS ended,
					MAX(CASE WHEN type = ? THEN date END) AS started
				FROM events WHERE user_id = ? GROUP BY book_id) AS ev ON ev.book_id = book.id`,
				model.EventFinished, model.EventDropped, model.EventReading,
				model.EventReading, model.EventReading, userID).
			Join("LEFT JOIN to_read AS shelf ON shelf.book_id = book.id AND shelf.user_id = ?", userID).
			OrderExpr(`CASE
				WHEN ev.finished THEN 1
				WHEN ev.dropped THEN 4
				WHEN ev.reading THEN 0
				WHEN shelf.book_id IS NOT NULL THEN 2
				ELSE 3
			END, ev.ended DESC, ev.started DESC, book.title COLLATE NOCASE, book.id`)
	}
}

// ListBooks returns books with people and the user's events, in bookOrder. filter may narrow the query
// (e.g. to one person's books) or sort it ahead of bookOrder; it may be nil.
func (db *DB) ListBooks(ctx context.Context, userID uuid.UUID, filter func(*bun.SelectQuery) *bun.SelectQuery) ([]*model.Book, error) {
	var books []*model.Book
	q := db.NewSelect().Model(&books).
		Relation("Credits", creditOrder).Relation("Credits.Person").
		Relation("SeriesRef").Relation("PublisherRef").
		Relation("Events", eventOrder(userID)).
		Relation("ToRead", mine(userID))
	if filter != nil {
		q = q.Apply(filter)
	}
	q = q.Apply(bookOrder(userID))
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	for _, b := range books {
		b.SplitRelations()
	}
	return books, nil
}

// GetBook loads a book with people and tags, plus the user's events when
// userID is not nil. Returns sql.ErrNoRows if missing.
func (db *DB) GetBook(ctx context.Context, id int64, userID uuid.UUID) (*model.Book, error) {
	b := &model.Book{ID: id}
	q := db.NewSelect().Model(b).WherePK().
		Relation("Credits", creditOrder).Relation("Credits.Person").
		Relation("SeriesRef").Relation("PublisherRef").
		Relation("Tags")
	if userID != uuid.Nil {
		q = q.Relation("Events", eventOrder(userID)).Relation("ToRead", mine(userID))
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	b.SplitRelations()
	return b, nil
}

// GetBookIDByISBN finds the book with either ISBN (empty ones are ignored);
// sql.ErrNoRows if there is none.
func (db *DB) GetBookIDByISBN(ctx context.Context, isbn10, isbn13 string) (int64, error) {
	var id int64
	err := db.NewSelect().Model((*model.Book)(nil)).Column("id").
		WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			if isbn10 != "" {
				q = q.WhereOr("isbn10 = ?", isbn10)
			}
			if isbn13 != "" {
				q = q.WhereOr("isbn13 = ?", isbn13)
			}
			return q.WhereOr("0") // no ISBN matches nothing
		}).
		Limit(1).Scan(ctx, &id)
	return id, err
}

// GetBookIDByTitleAuthors finds a book without an ISBN that has this title
// and exactly these authors, ignoring case; sql.ErrNoRows if there is none.
func (db *DB) GetBookIDByTitleAuthors(ctx context.Context, title string, authors []string) (int64, error) {
	var books []*model.Book
	err := db.NewSelect().Model(&books).
		Where("isbn10 IS NULL AND isbn13 IS NULL").
		Where("title = ? COLLATE NOCASE", title).
		Relation("Credits", creditOrder).Relation("Credits.Person").
		Scan(ctx)
	if err != nil {
		return 0, err
	}
	key := func(names []string) []string {
		out := make([]string, len(names))
		for i, n := range names {
			out[i] = strings.ToLower(n)
		}
		slices.Sort(out)
		return out
	}
	want := key(authors)
	for _, b := range books {
		b.SplitRelations()
		got := make([]string, len(b.Authors))
		for i, p := range b.Authors {
			got[i] = p.Name
		}
		if slices.Equal(key(got), want) {
			return b.ID, nil
		}
	}
	return 0, sql.ErrNoRows
}

func (db *DB) InsertBook(ctx context.Context, book *model.Book) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := saveRefs(ctx, tx, book); err != nil {
			return err
		}
		if _, err := tx.NewInsert().Model(book).Exec(ctx); err != nil {
			return conflict(err)
		}
		return saveRelations(ctx, tx, book)
	})
}

// UpdateBook replaces a book's fields, people and tags.
func (db *DB) UpdateBook(ctx context.Context, book *model.Book) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if err := saveRefs(ctx, tx, book); err != nil {
			return err
		}
		book.UpdatedAt = time.Now()
		res, err := tx.NewUpdate().Model(book).WherePK().ExcludeColumn("created_at").Exec(ctx)
		if err != nil {
			return conflict(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return sql.ErrNoRows
		}
		return saveRelations(ctx, tx, book)
	})
}

// saveRefs builds the book's relations (JoinRelations) and finds or creates
// its series and publisher, setting SeriesID/PublisherID (0, stored as NULL,
// when there is none).
func saveRefs(ctx context.Context, tx bun.Tx, book *model.Book) error {
	book.JoinRelations()
	book.SeriesID, book.PublisherID = 0, 0
	if s := book.SeriesRef; s != nil {
		if err := upsertByName(ctx, tx, s); err != nil {
			return fmt.Errorf("series %q: %w", s.Name, err)
		}
		book.SeriesID = s.ID
	}
	if p := book.PublisherRef; p != nil {
		if err := upsertByName(ctx, tx, p); err != nil {
			return fmt.Errorf("publisher %q: %w", p.Name, err)
		}
		book.PublisherID = p.ID
	}
	return nil
}

// saveRelations replaces the book's credits (built by saveRefs) and tags with
// those on book.
func saveRelations(ctx context.Context, tx bun.Tx, book *model.Book) error {
	for _, m := range []any{(*model.Credit)(nil), (*model.BookTag)(nil)} {
		if _, err := tx.NewDelete().Model(m).Where("book_id = ?", book.ID).Exec(ctx); err != nil {
			return err
		}
	}

	for _, c := range book.Credits {
		c.BookID = book.ID
		if err := upsertByName(ctx, tx, c.Person); err != nil {
			return fmt.Errorf("person %q: %w", c.Person.Name, err)
		}
		c.PersonID = c.Person.ID
		if _, err := tx.NewInsert().Model(c).On("CONFLICT DO NOTHING").Exec(ctx); err != nil {
			return err
		}
	}

	for _, t := range book.Tags {
		if err := upsertByName(ctx, tx, t); err != nil {
			return fmt.Errorf("tag %q: %w", t.Name, err)
		}
		link := &model.BookTag{BookID: book.ID, TagID: t.ID}
		if _, err := tx.NewInsert().Model(link).On("CONFLICT DO NOTHING").Exec(ctx); err != nil {
			return err
		}
	}
	return nil
}

// upsertByName inserts a row with a unique name (or finds the existing one)
// and sets its ID.
func upsertByName(ctx context.Context, tx bun.Tx, m any) error {
	_, err := tx.NewInsert().Model(m).
		On("CONFLICT (name) DO UPDATE").Set("name = EXCLUDED.name").
		Returning("id").
		Exec(ctx)
	return err
}

// GetPerson loads a person with the books they are credited on.
func (db *DB) GetPerson(ctx context.Context, id int64, userID uuid.UUID) (*model.Person, []*model.Book, error) {
	p := &model.Person{ID: id}
	if err := db.NewSelect().Model(p).WherePK().Scan(ctx); err != nil {
		return nil, nil, err
	}
	books, err := db.ListBooks(ctx, userID, func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("book.id IN (SELECT book_id FROM book_people WHERE person_id = ?)", id)
	})
	return p, books, err
}

// GetPublisher loads a publisher with its books.
func (db *DB) GetPublisher(ctx context.Context, id int64, userID uuid.UUID) (*model.Publisher, []*model.Book, error) {
	p := &model.Publisher{ID: id}
	if err := db.NewSelect().Model(p).WherePK().Scan(ctx); err != nil {
		return nil, nil, err
	}
	books, err := db.ListBooks(ctx, userID, func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("book.publisher_id = ?", id)
	})
	return p, books, err
}

// GetSeries loads a series with its books, in series number order (unnumbered
// last).
func (db *DB) GetSeries(ctx context.Context, id int64, userID uuid.UUID) (*model.Series, []*model.Book, error) {
	s := &model.Series{ID: id}
	if err := db.NewSelect().Model(s).WherePK().Scan(ctx); err != nil {
		return nil, nil, err
	}
	books, err := db.ListBooks(ctx, userID, func(q *bun.SelectQuery) *bun.SelectQuery {
		return q.Where("book.series_id = ?", id).
			OrderExpr("book.series_number IS NULL, book.series_number")
	})
	return s, books, err
}

// NameKind is a kind of named entry that books refer to: a person, publisher
// or series.
type NameKind struct {
	table string
	books string // selects the distinct ids of the books referring to entry ?
	move  string // makes references to entry ? (2nd arg) point at entry ? (1st)
}

var (
	PersonNames = NameKind{"people",
		"SELECT DISTINCT book_id FROM book_people WHERE person_id = ?",
		// a credit the target already has stays behind and is dropped
		// with the old person (ON DELETE CASCADE)
		"UPDATE OR IGNORE book_people SET person_id = ? WHERE person_id = ?"}
	PublisherNames = NameKind{"publishers",
		"SELECT id FROM books WHERE publisher_id = ?",
		"UPDATE books SET publisher_id = ? WHERE publisher_id = ?"}
	SeriesNames = NameKind{"series",
		"SELECT id FROM books WHERE series_id = ?",
		"UPDATE books SET series_id = ? WHERE series_id = ?"}
)

// NameTakenError is returned by Rename when the new name belongs to another
// entry and combining with it wasn't confirmed.
type NameTakenError struct {
	Books    int // books referring to the entry that has the name
	OwnBooks int // books referring to the renamed entry
}

func (e *NameTakenError) Error() string { return "name taken" }

// EntryName returns the name of entry id.
func (db *DB) EntryName(ctx context.Context, k NameKind, id int64) (string, error) {
	var name string
	err := db.NewSelect().Table(k.table).Column("name").Where("id = ?", id).Scan(ctx, &name)
	return name, err
}

// Rename renames entry id and returns its id. If another entry already has
// the name, Rename returns a *NameTakenError unless combine is set; then the
// entry's books move to the other entry, it is deleted, and the other entry's
// id is returned.
func (db *DB) Rename(ctx context.Context, k NameKind, id int64, name string, combine bool) (int64, error) {
	err := db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var ids []int64
		if err := tx.NewSelect().Table(k.table).Column("id").Where("id = ?", id).Scan(ctx, &ids); err != nil {
			return err
		}
		if len(ids) == 0 {
			return sql.ErrNoRows
		}
		ids = nil
		if err := tx.NewSelect().Table(k.table).Column("id").Where("name = ? AND id <> ?", name, id).Scan(ctx, &ids); err != nil {
			return err
		}
		if len(ids) == 0 {
			_, err := tx.NewUpdate().Table(k.table).Set("name = ?", name).Set("updated_at = ?", time.Now()).
				Where("id = ?", id).Exec(ctx)
			return err
		}
		other := ids[0]
		if !combine {
			e := &NameTakenError{}
			count := "SELECT COUNT(*) FROM (" + k.books + ")"
			if err := tx.NewRaw(count, other).Scan(ctx, &e.Books); err != nil {
				return err
			}
			if err := tx.NewRaw(count, id).Scan(ctx, &e.OwnBooks); err != nil {
				return err
			}
			return e
		}
		if _, err := tx.NewRaw(k.move, other, id).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.NewDelete().Table(k.table).Where("id = ?", id).Exec(ctx); err != nil {
			return err
		}
		id = other
		return nil
	})
	return id, err
}

// UsedCovers lists the cover files referenced by any book.
func (db *DB) UsedCovers(ctx context.Context) ([]string, error) {
	var names []string
	err := db.NewSelect().Model((*model.Book)(nil)).Distinct().Column("cover").
		Where("cover IS NOT NULL").Scan(ctx, &names)
	return names, err
}

// suggestSources are the book form fields Suggest knows: the names table and
// how its rows link to books.
var suggestSources = map[string]struct{ table, join, book string }{
	"authors":     {"people", "book_people AS l ON l.person_id = n.id", "l.book_id"},
	"translators": {"people", "book_people AS l ON l.person_id = n.id", "l.book_id"},
	"narrators":   {"people", "book_people AS l ON l.person_id = n.id", "l.book_id"},
	"tags":        {"tags", "book_tags AS l ON l.tag_id = n.id", "l.book_id"},
	"publisher":   {"publishers", "books AS l ON l.publisher_id = n.id", "l.id"},
	"series_name": {"series", "books AS l ON l.series_id = n.id", "l.id"},
}

// ValidSuggestField reports whether Suggest knows the form field.
func ValidSuggestField(field string) bool {
	_, ok := suggestSources[field]
	return ok
}

// Suggest returns up to limit names for the book form field (see
// suggestSources) that contain term (case-insensitive) and are used by at
// least one book, skipping those in exclude. People are suggested whatever
// their role. Names starting with term come first, then the most used.
func (db *DB) Suggest(ctx context.Context, field, term string, exclude []string, limit int) ([]model.Suggestion, error) {
	src, ok := suggestSources[field]
	if !ok {
		return nil, fmt.Errorf("unknown suggest field %q", field)
	}
	esc := likeEscaper.Replace(term)
	q := db.NewSelect().
		TableExpr(src.table+" AS n").
		Join("JOIN "+src.join).
		ColumnExpr("n.name").
		ColumnExpr("COUNT(DISTINCT "+src.book+") AS books").
		Where(`n.name LIKE ? ESCAPE '\'`, "%"+esc+"%")
	if len(exclude) > 0 {
		q = q.Where("n.name NOT IN (?)", bun.In(exclude))
	}
	var out []model.Suggestion
	err := q.Group("n.id").
		OrderExpr(`n.name LIKE ? ESCAPE '\' DESC, books DESC, n.name COLLATE NOCASE`, esc+"%").
		Limit(limit).
		Scan(ctx, &out)
	return out, err
}
