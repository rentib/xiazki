package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"xiazki/internal/model"
	"xiazki/internal/stats"

	"github.com/google/uuid"
	"github.com/uptrace/bun"
)

// UpsertReview sets the user's rating (0 clears it) and, if withOpinion, the
// opinion text for a book.
func (db *DB) UpsertReview(ctx context.Context, r *model.Review, withOpinion bool) error {
	q := db.NewInsert().Model(r).
		On("CONFLICT (user_id, book_id) DO UPDATE").
		Set("rating = EXCLUDED.rating").
		Set("updated_at = current_timestamp")
	if withOpinion {
		q = q.Set("opinion = EXCLUDED.opinion")
	}
	_, err := q.Exec(ctx)
	return err
}

// FillReview sets the user's rating and opinion for a book where they have
// none yet; existing ones are kept.
func (db *DB) FillReview(ctx context.Context, r *model.Review) error {
	_, err := db.NewInsert().Model(r).
		On("CONFLICT (user_id, book_id) DO UPDATE").
		Set("rating = COALESCE(review.rating, EXCLUDED.rating)").
		Set("opinion = COALESCE(review.opinion, EXCLUDED.opinion)").
		Set("updated_at = current_timestamp").
		Exec(ctx)
	return err
}

// DeleteReview removes the user's rating and opinion of a book, if any.
func (db *DB) DeleteReview(ctx context.Context, userID uuid.UUID, bookID int64) error {
	_, err := db.NewDelete().Model((*model.Review)(nil)).
		Where("user_id = ? AND book_id = ?", userID, bookID).
		Exec(ctx)
	return err
}

// GetReviews returns the user's own review (zero value if none) and everyone
// else's, newest first.
func (db *DB) GetReviews(ctx context.Context, bookID int64, userID uuid.UUID) (*model.Review, []*model.Review, error) {
	own := &model.Review{BookID: bookID, UserID: userID}
	err := db.NewSelect().Model(own).Where("book_id = ? AND user_id = ?", bookID, userID).Scan(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, err
	}
	var others []*model.Review
	err = db.NewSelect().Model(&others).
		Where("book_id = ? AND user_id != ?", bookID, userID).
		Relation("User", func(q *bun.SelectQuery) *bun.SelectQuery { return q.Column("id", "username") }).
		Order("review.created_at DESC").
		Scan(ctx)
	return own, others, err
}

func (db *DB) ReviewStats(ctx context.Context, bookID int64, userID uuid.UUID) (*model.ReviewStats, error) {
	var stats model.ReviewStats
	err := db.NewSelect().
		TableExpr("reviews").
		ColumnExpr("COALESCE(MAX(CASE WHEN user_id = ? THEN rating END), 0) AS user_rating", userID).
		ColumnExpr("COALESCE(AVG(rating), 0.0) AS average_rating").
		ColumnExpr("COUNT(rating) AS ratings_count").
		ColumnExpr("COUNT(opinion) AS opinions_count").
		ColumnExpr(`(SELECT COALESCE(json_group_object(rating, n), '{}') FROM
			(SELECT rating, COUNT(*) AS n FROM reviews WHERE book_id = ? AND rating IS NOT NULL GROUP BY rating)
		) AS ratings_spread`, bookID).
		Where("book_id = ?", bookID).
		Scan(ctx, &stats)
	return &stats, err
}

// ErrEventConflict is returned when an event contradicts existing ones.
var ErrEventConflict = errors.New("event conflicts with existing events")

// InsertEvent adds a reading/finished/dropped event. A user has at most one
// start (reading) and one end (finished/dropped) event per book, and the end
// may not precede the start; a new event replaces the old one of its kind.
// Starting a book takes it off the user's to-read shelf.
func (db *DB) InsertEvent(ctx context.Context, e *model.Event) error {
	if !e.Type.Valid() {
		return errors.New("unknown event type")
	}
	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		ends := []model.EventType{model.EventFinished, model.EventDropped}
		same, other, cmp := ends, []model.EventType{model.EventReading}, "date > ?"
		if e.Type == model.EventReading {
			same, other, cmp = other, ends, "date < ?"
		}
		mine := func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Where("user_id = ? AND book_id = ?", e.UserID, e.BookID)
		}

		n, err := tx.NewSelect().Model((*model.Event)(nil)).Apply(mine).
			Where("type IN (?)", bun.In(other)).Where(cmp, e.Date).
			Count(ctx)
		if err != nil {
			return err
		}
		if n > 0 {
			return ErrEventConflict
		}
		_, err = tx.NewDelete().Model((*model.Event)(nil)).
			Where("user_id = ? AND book_id = ?", e.UserID, e.BookID).
			Where("type IN (?)", bun.In(same)).
			Exec(ctx)
		if err != nil {
			return err
		}
		if e.Type == model.EventReading {
			_, err = tx.NewDelete().Model((*model.ToRead)(nil)).
				Where("user_id = ? AND book_id = ?", e.UserID, e.BookID).
				Exec(ctx)
			if err != nil {
				return err
			}
		}
		_, err = tx.NewInsert().Model(e).Exec(ctx)
		return err
	})
}

// SetToRead puts the book on (or takes it off) the user's to-read shelf.
// Both directions are idempotent.
func (db *DB) SetToRead(ctx context.Context, userID uuid.UUID, bookID int64, on bool) error {
	if !on {
		_, err := db.NewDelete().Model((*model.ToRead)(nil)).
			Where("user_id = ? AND book_id = ?", userID, bookID).Exec(ctx)
		return err
	}
	_, err := db.NewInsert().Model(&model.ToRead{UserID: userID, BookID: bookID}).
		On("CONFLICT DO NOTHING").Exec(ctx)
	return err
}

// DeleteEvent deletes the user's event; sql.ErrNoRows if it isn't theirs.
func (db *DB) DeleteEvent(ctx context.Context, id int64, userID uuid.UUID) error {
	res, err := db.NewDelete().Model((*model.Event)(nil)).
		Where("id = ? AND user_id = ?", id, userID).Exec(ctx)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// FinishedReads lists the user's finished books with a finish date in
// from..to (calendar days, inclusive), with each book's page count (0 when
// unknown).
func (db *DB) FinishedReads(ctx context.Context, userID uuid.UUID, from, to time.Time) ([]stats.Read, error) {
	var reads []stats.Read
	err := db.NewSelect().
		TableExpr("events AS e").
		Join("JOIN books AS b ON b.id = e.book_id").
		ColumnExpr("e.date AS date").
		ColumnExpr("COALESCE(b.page_count, 0) AS pages").
		Where("e.user_id = ? AND e.type = ?", userID, model.EventFinished).
		Where("date(e.date) BETWEEN ? AND ?", from.Format(time.DateOnly), to.Format(time.DateOnly)).
		OrderExpr("e.date").
		Scan(ctx, &reads)
	return reads, err
}

// FirstFinish is the date of the user's earliest finished book, zero if none.
func (db *DB) FirstFinish(ctx context.Context, userID uuid.UUID) (time.Time, error) {
	var first time.Time
	err := db.NewSelect().
		Model((*model.Event)(nil)).
		Column("date").
		Where("user_id = ? AND type = ?", userID, model.EventFinished).
		Order("date").
		Limit(1).
		Scan(ctx, &first)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	return first, err
}
