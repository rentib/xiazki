package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"xiazki/internal/model"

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

// ListBooks returns books (newest first) with people and the user's events.
// filter may narrow the query (e.g. to one person's books); it may be nil.
func (db *DB) ListBooks(ctx context.Context, userID uuid.UUID, filter func(*bun.SelectQuery) *bun.SelectQuery) ([]*model.Book, error) {
	var books []*model.Book
	q := db.NewSelect().Model(&books).
		Relation("Credits", creditOrder).Relation("Credits.Person").
		Relation("Events", eventOrder(userID)).
		Relation("ToRead", mine(userID)).
		Order("book.created_at DESC", "book.id DESC")
	if filter != nil {
		q = q.Apply(filter)
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	for _, b := range books {
		b.SplitCredits()
	}
	return books, nil
}

// GetBook loads a book with people and tags, plus the user's events when
// userID is not nil. Returns sql.ErrNoRows if missing.
func (db *DB) GetBook(ctx context.Context, id int64, userID uuid.UUID) (*model.Book, error) {
	return getBook(ctx, db, id, userID)
}

func getBook(ctx context.Context, idb bun.IDB, id int64, userID uuid.UUID) (*model.Book, error) {
	b := &model.Book{ID: id}
	q := idb.NewSelect().Model(b).WherePK().
		Relation("Credits", creditOrder).Relation("Credits.Person").
		Relation("Tags")
	if userID != uuid.Nil {
		q = q.Relation("Events", eventOrder(userID)).Relation("ToRead", mine(userID))
	}
	if err := q.Scan(ctx); err != nil {
		return nil, err
	}
	b.SplitCredits()
	return b, nil
}

func (db *DB) InsertBook(ctx context.Context, book *model.Book) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewInsert().Model(book).Exec(ctx); err != nil {
			return conflict(err)
		}
		return saveRelations(ctx, tx, book)
	})
}

// UpdateBook replaces a book's fields, people and tags.
func (db *DB) UpdateBook(ctx context.Context, book *model.Book) error {
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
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

// saveRelations replaces the book's credits and tags with those on book.
func saveRelations(ctx context.Context, tx bun.Tx, book *model.Book) error {
	for _, m := range []any{(*model.Credit)(nil), (*model.BookTag)(nil)} {
		if _, err := tx.NewDelete().Model(m).Where("book_id = ?", book.ID).Exec(ctx); err != nil {
			return err
		}
	}

	book.JoinCredits()
	for _, c := range book.Credits {
		if err := resolvePerson(ctx, tx, c.Person); err != nil {
			return fmt.Errorf("person %q: %w", c.Person.Name, err)
		}
		c.PersonID = c.Person.ID
		// A name and its alias may both be listed; keep the first.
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

// resolvePerson sets p.ID by OpenLibrary key, alias, or name, creating the
// person if none matches.
func resolvePerson(ctx context.Context, tx bun.Tx, p *model.Person) error {
	lookups := []*bun.SelectQuery{
		tx.NewSelect().Model((*model.PersonAlias)(nil)).Column("person_id").Where("name = ?", p.Name),
	}
	if p.OLKey != "" {
		lookups = append([]*bun.SelectQuery{
			tx.NewSelect().Model((*model.Person)(nil)).Column("id").Where("ol_key = ?", p.OLKey),
		}, lookups...)
	}
	for _, q := range lookups {
		err := q.Limit(1).Scan(ctx, &p.ID)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	_, err := tx.NewInsert().Model(p).
		On("CONFLICT (name) DO UPDATE").
		Set("ol_key = COALESCE(ol_key, EXCLUDED.ol_key)").
		Returning("id").
		Exec(ctx)
	return err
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

// MergePeople moves all credits and aliases of dupID onto keepID, records the
// duplicate's name as an alias, and deletes the duplicate.
func (db *DB) MergePeople(ctx context.Context, keepID, dupID int64) error {
	if keepID == dupID {
		return errors.New("cannot merge a person into themselves")
	}
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		dup := &model.Person{ID: dupID}
		if err := tx.NewSelect().Model(dup).WherePK().Scan(ctx); err != nil {
			return err
		}
		stmts := []struct {
			q    string
			args []any
		}{
			{"UPDATE OR IGNORE book_people SET person_id = ? WHERE person_id = ?", []any{keepID, dupID}},
			{"UPDATE person_aliases SET person_id = ? WHERE person_id = ?", []any{keepID, dupID}},
			// delete before copying ol_key/name over: both are UNIQUE
			{"DELETE FROM people WHERE id = ?", []any{dupID}},
			{"INSERT INTO person_aliases (name, person_id) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET person_id = EXCLUDED.person_id", []any{dup.Name, keepID}},
			{"UPDATE people SET ol_key = COALESCE(ol_key, ?), bio = COALESCE(bio, ?) WHERE id = ?", []any{nullStr(dup.OLKey), nullStr(dup.Bio), keepID}},
		}
		for _, s := range stmts {
			if _, err := tx.ExecContext(ctx, s.q, s.args...); err != nil {
				return err
			}
		}
		return nil
	})
}

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// UsedCovers lists the cover files referenced by any book.
func (db *DB) UsedCovers(ctx context.Context) ([]string, error) {
	var names []string
	err := db.NewSelect().Model((*model.Book)(nil)).Distinct().Column("cover").
		Where("cover IS NOT NULL").Scan(ctx, &names)
	return names, err
}
