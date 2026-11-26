package main

import (
	_ "embed"
	"fmt"
	"strings"

	"xiazki/internal/utils"
)

//go:embed isbns.txt
var isbnList string

// ParseISBNs reads one ISBN per line; "#" starts a comment and blank lines
// are ignored. ISBNs are returned normalized, in file order.
func ParseISBNs(text string) ([]string, error) {
	var isbns []string
	for i, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		isbn, err := utils.StringToISBN(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		isbns = append(isbns, isbn)
	}
	return isbns, nil
}
