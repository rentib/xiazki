package scrape

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"xiazki/internal/services/httpjson"

	"golang.org/x/net/html"
)

const page = `<html><body>
<h1 id="t" class="title big">  Dune
  Messiah </h1>
<div class="desc"><p>First  line.</p><p>Second<br>third</p><script>x()</script></div>
<a href="/autor/1/a">A</a><a href="/autor/2/b">B</a><a href="/x">C</a>
</body></html>`

func parse(t *testing.T) *html.Node {
	t.Helper()
	n, err := html.Parse(strings.NewReader(page))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestQueries(t *testing.T) {
	n := parse(t)
	if got := Text(Find(n, ID("t"))); got != "Dune Messiah" {
		t.Errorf("Text(#t) = %q", got)
	}
	if Find(n, All(Tag("h1"), Class("big"))) == nil || Find(n, Class("bi")) != nil {
		t.Error("Class matching")
	}
	if got := Text(Find(n, Class("desc"))); got != "First line.\nSecond\nthird" {
		t.Errorf("Text(.desc) = %q", got)
	}
	var names []string
	for _, a := range FindAll(n, AttrPrefix("href", "/autor/")) {
		names = append(names, Text(a))
	}
	if strings.Join(names, ",") != "A,B" {
		t.Errorf("authors = %v", names)
	}
	if Find(nil, Tag("a")) != nil || Text(nil) != "" || Attr(nil, "id") != "" {
		t.Error("nil handling")
	}
}

func TestGet(t *testing.T) {
	var ua, lang string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		ua, lang = r.UserAgent(), r.Header.Get("Accept-Language")
		_, _ = w.Write([]byte(page))
	}))
	defer srv.Close()
	Gap = 0
	n, err := Get(context.Background(), srv.URL, http.Header{"Accept-Language": {"pl"}})
	if err != nil || Text(Find(n, Tag("h1"))) != "Dune Messiah" {
		t.Fatalf("n=%v err=%v", n, err)
	}
	if ua != BrowserUA || lang != "pl" {
		t.Errorf("ua=%q lang=%q", ua, lang)
	}
	if _, err := Get(context.Background(), srv.URL+"/missing", nil); !errors.Is(err, httpjson.ErrNotFound) {
		t.Errorf("missing: %v", err)
	}
}

func TestGap(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	Gap = 100 * time.Millisecond
	defer func() { Gap = 0 }()
	start := time.Now()
	for range Burst + 2 {
		if _, err := Get(context.Background(), srv.URL, nil); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d < 200*time.Millisecond {
		t.Errorf("Burst+2 requests took %v, want ≥ 200ms", d)
	}
}

func TestPostForm(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.FormValue("phrase") != "a b" || r.Header.Get("X-Requested-With") != "XMLHttpRequest" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()
	Gap = 0
	body, err := PostForm(context.Background(), srv.URL, url.Values{"phrase": {"a b"}}, http.Header{"X-Requested-With": {"XMLHttpRequest"}})
	if err != nil || string(body) != "ok" {
		t.Fatalf("body=%q err=%v", body, err)
	}
}
