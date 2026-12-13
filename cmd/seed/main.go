// Command seed fills a fresh development database: a dev admin (dev/dev)
// and the reading history in books.csv, imported as from the profile page.
package main

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log"
	"os"

	"xiazki/internal/database"
	"xiazki/internal/handler"
	"xiazki/internal/model"
	"xiazki/web/template/profile"

	"github.com/joho/godotenv"
)

//go:embed books.csv
var books []byte

func env(key, def string) string { return cmp.Or(os.Getenv(key), def) }

func main() {
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: .env file not found: %v", err)
	}
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	if os.Getenv("XIAZKI_MODE") == "prod" {
		return errors.New("refusing to seed with XIAZKI_MODE=prod")
	}
	db, err := database.InitDB(env("XIAZKI_DB_PATH", "xiazki.db"))
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() { _ = db.Close() }()
	switch has, err := db.HasUsers(ctx); {
	case err != nil:
		return err
	case has:
		return errors.New("database already has users")
	}

	h, err := handler.NewHandler(db, handler.Config{
		CoversDir:         env("XIAZKI_COVERS_DIR", "covers"),
		GoogleBooksAPIKey: os.Getenv("XIAZKI_GOOGLE_BOOKS_API_KEY"),
		HardcoverAPIKey:   os.Getenv("XIAZKI_HARDCOVER_API_KEY"),
	})
	if err != nil {
		return fmt.Errorf("init handler: %w", err)
	}
	u := &model.User{Username: "dev"}
	if err := u.SetPassword("dev"); err != nil {
		return err
	}
	if err := db.CreateUser(ctx, u); err != nil {
		return fmt.Errorf("create user: %w", err)
	}
	results, err := h.ImportCSV(ctx, u.ID, bytes.NewReader(books))
	if err != nil {
		return fmt.Errorf("import: %w", err)
	}
	added := 0
	for _, r := range results {
		if r.Outcome == profile.ImportAdded {
			added++
		} else {
			log.Printf("line %d %s: %s %s", r.Line, r.ISBN, r.Outcome, r.Msg)
		}
	}
	fmt.Printf("added %d of %d books; log in as dev / dev\n", added, len(results))
	return nil
}
