// Command seed fills a fresh development database with a dev admin
// (dev/dev), real books fetched by ISBN and some reading activity.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"time"

	"xiazki/internal/covers"
	"xiazki/internal/database"
	"xiazki/internal/handler"
	"xiazki/internal/services/googlebooks"
	"xiazki/internal/services/openlibrary"

	"github.com/joho/godotenv"
)

func checkEnv(getenv func(string) string) error {
	if getenv("XIAZKI_MODE") == "prod" {
		return errors.New("refusing to seed with XIAZKI_MODE=prod")
	}
	return nil
}

func env(key, def string) string { return cmp.Or(os.Getenv(key), def) }

func main() {
	if err := checkEnv(os.Getenv); err != nil {
		log.Fatal(err)
	}
	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: .env file not found: %v", err)
	}
	if err := checkEnv(os.Getenv); err != nil {
		log.Fatal(err)
	}

	isbns, err := ParseISBNs(isbnList)
	if err != nil {
		log.Fatal(err)
	}
	db, err := database.InitDB(env("XIAZKI_DB_PATH", "xiazki.db"))
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	store, err := covers.New(env("XIAZKI_COVERS_DIR", "covers"))
	if err != nil {
		log.Fatal(err)
	}

	var fetchers []handler.Fetcher
	if key := os.Getenv("XIAZKI_GOOGLE_BOOKS_API_KEY"); key != "" {
		fetchers = append(fetchers, googlebooks.NewFetcher(key))
	}
	fetchers = append(fetchers, openlibrary.NewFetcher())

	s := &Seeder{
		DB:         db,
		Fetchers:   fetchers,
		FetchCover: store.Fetch,
		Rand:       rand.New(rand.NewPCG(1, 2)),
		Now:        time.Now(),
		Logf:       log.Printf,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	_, sum, err := s.Run(ctx, isbns)
	if err != nil {
		log.Fatal(err) //nolint:gocritic // exiting; deferred cleanup is moot
	}
	fmt.Printf("added %d books, skipped %d; log in as %s / %s\n", sum.Added, sum.Skipped, devUser, devPassword)
}
