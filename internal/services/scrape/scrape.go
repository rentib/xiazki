// Package scrape fetches and queries HTML pages of book sites that have no
// API. Requests to one host are spaced out so bulk lookups (CSV import)
// don't get the server blocked.
package scrape

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"xiazki/internal/services/httpjson"

	"golang.org/x/net/html"
	"golang.org/x/time/rate"
)

// BrowserUA is sent because sites serve bots a stripped page or a captcha.
const BrowserUA = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"

// Gap is the least time between two requests to the same host once a burst
// of up to Burst quick ones is spent: one interactive lookup stays fast, a
// CSV import is paced. Tests set Gap to zero.
var Gap = time.Second

const Burst = 3

var limiters sync.Map // host → *rate.Limiter

func wait(ctx context.Context, host string) error {
	if Gap <= 0 {
		return nil
	}
	l, _ := limiters.LoadOrStore(host, rate.NewLimiter(rate.Every(Gap), Burst))
	return l.(*rate.Limiter).Wait(ctx)
}

// Get fetches and parses the HTML page at u, with httpjson.Fetch's errors and
// retry. header is added to the request (e.g. Accept-Language).
func Get(ctx context.Context, u string, header http.Header) (*html.Node, error) {
	body, err := fetch(ctx, http.MethodGet, u, nil, header)
	if err != nil {
		return nil, err
	}
	return html.Parse(bytes.NewReader(body))
}

// PostForm posts form to u and returns the raw response body (sites' own
// AJAX endpoints), with Get's errors, retry and pacing.
func PostForm(ctx context.Context, u string, form url.Values, header http.Header) ([]byte, error) {
	h := http.Header{"Content-Type": {"application/x-www-form-urlencoded"}}
	for k, vs := range header {
		h[k] = vs
	}
	return fetch(ctx, http.MethodPost, u, []byte(form.Encode()), h)
}

func fetch(ctx context.Context, method, u string, body []byte, header http.Header) ([]byte, error) {
	pu, err := url.Parse(u)
	if err != nil {
		return nil, err
	}
	return httpjson.Fetch(ctx, func() (*http.Request, error) {
		if err := wait(ctx, pu.Host); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", BrowserUA)
		req.Header.Set("Accept", "text/html,application/xhtml+xml")
		for k, vs := range header {
			req.Header[k] = vs
		}
		return req, nil
	})
}

// Matcher selects element nodes.
type Matcher func(*html.Node) bool

// Tag matches elements by tag name.
func Tag(name string) Matcher {
	return func(n *html.Node) bool { return n.Data == name }
}

// ID matches the element with id.
func ID(id string) Matcher {
	return func(n *html.Node) bool { return Attr(n, "id") == id }
}

// Class matches elements having class among their classes.
func Class(class string) Matcher {
	return func(n *html.Node) bool {
		return slices.Contains(strings.Fields(Attr(n, "class")), class)
	}
}

// AttrIs matches elements whose attribute key equals val.
func AttrIs(key, val string) Matcher {
	return func(n *html.Node) bool { return Attr(n, key) == val }
}

// AttrContains matches elements whose attribute key contains sub.
func AttrContains(key, sub string) Matcher {
	return func(n *html.Node) bool {
		v, ok := attr(n, key)
		return ok && strings.Contains(v, sub)
	}
}

// AttrPrefix matches elements whose attribute key starts with prefix.
func AttrPrefix(key, prefix string) Matcher {
	return func(n *html.Node) bool {
		v, ok := attr(n, key)
		return ok && strings.HasPrefix(v, prefix)
	}
}

// All matches elements every matcher matches.
func All(ms ...Matcher) Matcher {
	return func(n *html.Node) bool {
		for _, m := range ms {
			if !m(n) {
				return false
			}
		}
		return true
	}
}

// Find returns the first element under n (n included) that m matches, or nil.
func Find(n *html.Node, m Matcher) *html.Node {
	if n == nil {
		return nil
	}
	if n.Type == html.ElementNode && m(n) {
		return n
	}
	for d := range n.Descendants() {
		if d.Type == html.ElementNode && m(d) {
			return d
		}
	}
	return nil
}

// FindAll returns the elements under n that m matches, in document order.
func FindAll(n *html.Node, m Matcher) []*html.Node {
	if n == nil {
		return nil
	}
	var out []*html.Node
	for d := range n.Descendants() {
		if d.Type == html.ElementNode && m(d) {
			out = append(out, d)
		}
	}
	return out
}

// Attr returns n's attribute key, or "".
func Attr(n *html.Node, key string) string {
	v, _ := attr(n, key)
	return v
}

func attr(n *html.Node, key string) (string, bool) {
	if n == nil {
		return "", false
	}
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val, true
		}
	}
	return "", false
}

// Text returns n's text content with runs of whitespace collapsed to one
// space and <br> read as a line break; script and style are skipped.
func Text(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch {
		case n.Type == html.TextNode:
			b.WriteString(strings.ReplaceAll(n.Data, "\n", " "))
		case n.Type == html.ElementNode && (n.Data == "script" || n.Data == "style"):
			return
		case n.Type == html.ElementNode && n.Data == "br":
			b.WriteString("\n")
		case n.Type == html.ElementNode && (n.Data == "p" || n.Data == "div") && b.Len() > 0:
			b.WriteString("\n")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(n)
	lines := strings.Split(b.String(), "\n")
	out := lines[:0]
	for _, l := range lines {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}
