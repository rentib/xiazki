// Package covers stores book cover images on disk, content-addressed by
// SHA-256, so files are immutable and identical images are stored once.
package covers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"syscall"
	"time"
)

const maxSize = 10 << 20

var (
	ErrNotImage = errors.New("not a JPEG, PNG, WebP or GIF image")
	ErrTooLarge = errors.New("image is larger than 10 MB")
	ErrBlocked  = errors.New("address not allowed")

	exts = map[string]string{
		"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "image/gif": "gif",
	}
	nameRe = regexp.MustCompile(`^[0-9a-f]{64}\.(jpg|png|webp|gif)$`)
)

// ValidName reports whether name is a file name Save could have produced.
// Check every name that comes from a request before touching the disk.
func ValidName(name string) bool { return nameRe.MatchString(name) }

type Store struct {
	Dir    string
	client *http.Client
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, err
	}
	return &Store{Dir: dir, client: newClient(false)}, nil
}

// newClient returns a client that refuses to connect to loopback, private,
// link-local and similar addresses (SSRF guard). The check runs on the
// resolved IP of every connection, so redirects and DNS tricks are covered.
func newClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if !allowPrivate && (ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
				ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast()) {
				return ErrBlocked
			}
			return nil
		},
	}
	return &http.Client{
		Timeout:   15 * time.Second,
		Transport: &http.Transport{DialContext: dialer.DialContext, Proxy: nil},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

func (s *Store) Path(name string) string { return filepath.Join(s.Dir, name) }

// Save stores an image and returns its file name.
func (s *Store) Save(r io.Reader) (string, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxSize+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxSize {
		return "", ErrTooLarge
	}
	ext, ok := exts[http.DetectContentType(data)]
	if !ok {
		return "", ErrNotImage
	}
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:]) + "." + ext
	if _, err := os.Stat(s.Path(name)); err == nil {
		return name, nil
	}
	tmp, err := os.CreateTemp(s.Dir, ".upload-*")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", err
	}
	if err := tmp.Close(); err != nil {
		return "", err
	}
	return name, os.Rename(tmp.Name(), s.Path(name))
}

// Fetch downloads an image from an http(s) URL and stores it.
func (s *Store) Fetch(ctx context.Context, rawURL string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("not an http(s) URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "xiazki/1.0 (self-hosted book tracker)")
	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s: %w", u.Host, errors.Unwrap(err))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: %s", u.Host, resp.Status)
	}
	return s.Save(resp.Body)
}

// Sweep deletes stored covers that are not in used.
func (s *Store) Sweep(used []string) error {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if ValidName(e.Name()) && !slices.Contains(used, e.Name()) {
			errs = append(errs, os.Remove(s.Path(e.Name())))
		}
	}
	return errors.Join(errs...)
}
