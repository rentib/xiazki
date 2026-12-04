package handler

import (
	"net/http"
	"testing"
)

func TestStatusText(t *testing.T) {
	for code, want := range map[int]string{
		http.StatusNotFound:        "Not found",
		http.StatusTooManyRequests: "Too many requests",
		http.StatusForbidden:       "Forbidden",
		999:                        "",
	} {
		if got := statusText(code); got != want {
			t.Errorf("statusText(%d) = %q, want %q", code, got, want)
		}
	}
}
