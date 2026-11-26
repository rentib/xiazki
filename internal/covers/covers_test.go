package covers

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func pngBytes(t *testing.T) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newStore(t *testing.T) *Store {
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSave(t *testing.T) {
	s := newStore(t)
	img := pngBytes(t)
	a, err := s.Save(bytes.NewReader(img))
	if err != nil || !ValidName(a) || !strings.HasSuffix(a, ".png") {
		t.Fatalf("Save = %q, %v", a, err)
	}
	b, _ := s.Save(bytes.NewReader(img))
	if a != b {
		t.Errorf("same image got two names: %s, %s", a, b)
	}
	if _, err := s.Save(strings.NewReader("<html>nope</html>")); !errors.Is(err, ErrNotImage) {
		t.Errorf("html accepted: %v", err)
	}
	big := append(pngBytes(t), make([]byte, maxSize)...)
	if _, err := s.Save(bytes.NewReader(big)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversize accepted: %v", err)
	}
	entries, _ := os.ReadDir(s.Dir)
	if len(entries) != 1 {
		t.Errorf("%d files in store, want 1 (no temp leftovers)", len(entries))
	}
}

func TestFetch(t *testing.T) {
	img := pngBytes(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/img", http.StatusFound)
			return
		}
		_, _ = w.Write(img)
	}))
	defer srv.Close()
	s := newStore(t)

	// The test server is on loopback, so the default guard must refuse it.
	if _, err := s.Fetch(context.Background(), srv.URL+"/img"); !errors.Is(err, ErrBlocked) {
		t.Fatalf("loopback not blocked: %v", err)
	}
	if _, err := s.Fetch(context.Background(), "file:///etc/passwd"); err == nil {
		t.Fatal("file:// accepted")
	}

	s.client = newClient(true)
	name, err := s.Fetch(context.Background(), srv.URL+"/redirect")
	if err != nil || !ValidName(name) {
		t.Fatalf("Fetch = %q, %v", name, err)
	}
}

func TestValidName(t *testing.T) {
	for _, bad := range []string{"", "../xiazki.db", strings.Repeat("a", 64) + ".svg", strings.Repeat("A", 64) + ".png", "x.png"} {
		if ValidName(bad) {
			t.Errorf("ValidName(%q) = true", bad)
		}
	}
}

func TestSweep(t *testing.T) {
	s := newStore(t)
	keep, _ := s.Save(bytes.NewReader(pngBytes(t)))
	gif := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	drop, err := s.Save(bytes.NewReader(gif))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Sweep([]string{keep}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(s.Path(keep)); err != nil {
		t.Error("used cover removed")
	}
	if _, err := os.Stat(s.Path(drop)); !os.IsNotExist(err) {
		t.Error("orphan cover kept")
	}
}
