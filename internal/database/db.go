package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"xiazki/internal/model"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"github.com/uptrace/bun/driver/sqliteshim"
)

type DB struct {
	*bun.DB
}

// ErrConflict is returned when a write violates a UNIQUE constraint.
var ErrConflict = errors.New("already exists")

func conflict(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return fmt.Errorf("%w: %v", ErrConflict, err)
	}
	return err
}

var indexes = []string{
	"CREATE INDEX IF NOT EXISTS events_user_book ON events (user_id, book_id)",
	"CREATE INDEX IF NOT EXISTS book_people_person ON book_people (person_id)",
	"CREATE INDEX IF NOT EXISTS reviews_book ON reviews (book_id)",
	"CREATE INDEX IF NOT EXISTS sessions_user ON sessions (user_id)",
	"CREATE INDEX IF NOT EXISTS books_series ON books (series_id)",
	"CREATE INDEX IF NOT EXISTS books_publisher ON books (publisher_id)",
}

func InitDB(path string) (*DB, error) {
	sqldb, err := sql.Open(sqliteshim.ShimName, "file:"+path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// PRAGMAs are per-connection and the DSN syntax differs between the
	// drivers sqliteshim may pick, so pin one connection and set them here.
	sqldb.SetMaxOpenConns(1)
	for _, p := range []string{"foreign_keys = ON", "journal_mode = WAL", "busy_timeout = 5000", "synchronous = NORMAL"} {
		// The first query is where the file is actually opened.
		if _, err := sqldb.Exec("PRAGMA " + p); err != nil {
			_ = sqldb.Close()
			return nil, fmt.Errorf("open %s (is its directory writable?): %w", path, err)
		}
	}

	db := &DB{bun.NewDB(sqldb, sqlitedialect.New())}
	db.RegisterModel((*model.BookTag)(nil))
	if err := db.createSchema(context.Background(), path); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create schema in %s: %w", path, err)
	}
	return db, nil
}

// createSchema creates all tables on a fresh database and refuses to run on a
// database created by a different schema version (there are no migrations).
func (db *DB) createSchema(ctx context.Context, path string) error {
	var version, tables int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type = 'table'").Scan(&tables); err != nil {
		return err
	}
	if version == model.SchemaVersion {
		return nil
	}
	if version != 0 || tables != 0 {
		return fmt.Errorf("database %s has schema version %d, expected %d: delete it to start fresh", path, version, model.SchemaVersion)
	}

	return db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		for _, m := range model.Models {
			q := tx.NewCreateTable().Model(m).WithForeignKeys()
			if fk, ok := m.(interface{ ForeignKeys() []string }); ok {
				for _, k := range fk.ForeignKeys() {
					q = q.ForeignKey(k)
				}
			}
			if _, err := q.Exec(ctx); err != nil {
				return err
			}
		}
		for _, idx := range indexes {
			if _, err := tx.ExecContext(ctx, idx); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", model.SchemaVersion))
		return err
	})
}
