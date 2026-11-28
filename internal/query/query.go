// Package query parses the /books search box: free text plus tag:name and
// tag:"multi word" terms.
package query

import (
	"strings"
	"unicode"
)

const tagPrefix = "tag:"

// Parse splits q into free text (its remaining words joined by single spaces)
// and the names of its tag terms, in order. The prefix is case-insensitive; a
// quoted name runs to the closing quote (or the end of q); empty names are
// dropped.
func Parse(q string) (text string, tags []string) {
	var words []string
	for {
		q = strings.TrimLeftFunc(q, unicode.IsSpace)
		if q == "" {
			break
		}
		if len(q) >= len(tagPrefix) && strings.EqualFold(q[:len(tagPrefix)], tagPrefix) {
			var name string
			name, q = tagName(q[len(tagPrefix):])
			if name = strings.TrimSpace(name); name != "" {
				tags = append(tags, name)
			}
			continue
		}
		end := strings.IndexFunc(q, unicode.IsSpace)
		if end < 0 {
			end = len(q)
		}
		words = append(words, q[:end])
		q = q[end:]
	}
	return strings.Join(words, " "), tags
}

// tagName reads a tag name from the start of s and returns it with the rest.
func tagName(s string) (name, rest string) {
	if quoted, ok := strings.CutPrefix(s, `"`); ok {
		if i := strings.IndexByte(quoted, '"'); i >= 0 {
			return quoted[:i], quoted[i+1:]
		}
		return quoted, ""
	}
	end := strings.IndexFunc(s, unicode.IsSpace)
	if end < 0 {
		return s, ""
	}
	return s[:end], s[end:]
}

// TagTerm is the search term that finds books tagged name (quoted when it
// has spaces or quotes).
func TagTerm(name string) string {
	if strings.ContainsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || r == '"' }) {
		return tagPrefix + `"` + name + `"`
	}
	return tagPrefix + name
}
