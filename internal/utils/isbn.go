package utils

import (
	"fmt"
	"strconv"
	"strings"
)

func StringToISBN(isbn string) (string, error) {
	result := isbn
	result = strings.ReplaceAll(result, "-", "")
	result = strings.ReplaceAll(result, " ", "")

	if !IsValidISBN(result) {
		return isbn, fmt.Errorf("invalid ISBN: %s", isbn)
	}

	return result, nil
}

func IsValidISBN(isbn string) bool {
	return IsValidISBN10(isbn) || IsValidISBN13(isbn)
}

func IsValidISBN10(isbn string) bool {
	if len(isbn) != 10 {
		return false
	}

	sum := 0
	for i := range 9 {
		digit, err := strconv.Atoi(string(isbn[i]))
		if err != nil {
			return false
		}
		sum += (i + 1) * digit
	}

	checkChar := isbn[9]
	var checkValue int
	if checkChar == 'X' {
		checkValue = 10
	} else {
		digit, err := strconv.Atoi(string(checkChar))
		if err != nil {
			return false
		}
		checkValue = digit
	}
	sum += 10 * checkValue

	return sum%11 == 0
}

func IsValidISBN13(isbn string) bool {
	if len(isbn) != 13 {
		return false
	}

	sum := 0
	for i := range 12 {
		digit, err := strconv.Atoi(string(isbn[i]))
		if err != nil {
			return false
		}
		if i%2 == 0 {
			sum += digit
		} else {
			sum += 3 * digit
		}
	}

	checkDigit, err := strconv.Atoi(string(isbn[12]))
	if err != nil {
		return false
	}
	calculatedCheckDigit := (10 - (sum % 10)) % 10

	return checkDigit == calculatedCheckDigit
}

// ISBNPair returns both forms of a valid ISBN. ISBN-10 is "" for 979-
// prefixed ISBN-13s, which have no ISBN-10 equivalent.
func ISBNPair(isbn string) (isbn10, isbn13 string) {
	switch {
	case IsValidISBN10(isbn):
		body := "978" + isbn[:9]
		return isbn, body + strconv.Itoa(isbn13Check(body))
	case IsValidISBN13(isbn):
		if !strings.HasPrefix(isbn, "978") {
			return "", isbn
		}
		body := isbn[3:12]
		sum := 0
		for i, c := range body {
			sum += (10 - i) * int(c-'0')
		}
		check := (11 - sum%11) % 11
		if check == 10 {
			return body + "X", isbn
		}
		return body + strconv.Itoa(check), isbn
	}
	return "", ""
}

func isbn13Check(body string) int {
	sum := 0
	for i, c := range body {
		w := 1
		if i%2 == 1 {
			w = 3
		}
		sum += w * int(c-'0')
	}
	return (10 - sum%10) % 10
}
