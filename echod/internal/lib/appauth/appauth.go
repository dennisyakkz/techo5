// Package appauth reads the app's auth file: the logins the app on the device (feature/app) shares with
// the daemon for its server's services, in the format docs/app-screen-protocol.md fixes ("The auth
// file"). The app writes it, and keeps it current; the daemon only reads it, and never writes, logs,
// shows or exports a token from it.
package appauth

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"
)

// Format is the auth format this package reads.
const Format = 1

// MaxSize is the largest auth file read.
const MaxSize = 16 << 10

// maxToken bounds a token: it goes into a header.
const maxToken = 4 << 10

// Margin is how long before it expires a token is no longer used: a turn begun with it has to be able
// to open its connection.
const Margin = 30 * time.Second

// File is an auth file as read.
type File struct {
	Format int      `json:"format"`
	App    string   `json:"app"`
	Voice  *Service `json:"voice"`
}

// Service is one of the app's server's services: where it is, and the login for it.
type Service struct {
	URL       string    `json:"url"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

// LogValue keeps the token out of the log: the address and when it expires only.
func (s Service) LogValue() slog.Value {
	return slog.GroupValue(slog.String("url", s.URL), slog.Time("expires_at", s.ExpiresAt))
}

// String keeps the token out of anything that prints a Service.
func (s Service) String() string {
	return fmt.Sprintf("%s (until %s)", s.URL, s.ExpiresAt.Format(time.RFC3339))
}

// Valid is whether the service can be used at now: its token has longer than Margin to go.
func (s *Service) Valid(now time.Time) bool {
	return s != nil && s.ExpiresAt.After(now.Add(Margin))
}

// ErrOpen is an auth file others than its owner can read: a token in it may have been seen.
var ErrOpen = errors.New("appauth: the file can be read by others than its owner")

// Parse reads an auth file's bytes, and refuses one that cannot be trusted: another format, or a
// service with no secure address, no token, one that is not a single line, or no expiry.
func Parse(b []byte) (File, error) {
	if len(b) > MaxSize {
		return File{}, fmt.Errorf("appauth: %d bytes, more than %d", len(b), MaxSize)
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		// The error can quote the file, token and all.
		return File{}, errors.New("appauth: not JSON")
	}
	if f.Format != Format {
		return File{}, fmt.Errorf("appauth: format %d, not %d", f.Format, Format)
	}
	if f.Voice != nil {
		if err := f.Voice.check(); err != nil {
			return File{}, fmt.Errorf("appauth: voice: %w", err)
		}
	}
	return f, nil
}

func (s Service) check() error {
	u, err := url.Parse(s.URL)
	if err != nil || u.Scheme != "wss" || u.Host == "" || u.User != nil {
		return errors.New("the address is not a wss:// one")
	}
	if s.Token == "" || len(s.Token) > maxToken || strings.ContainsFunc(s.Token, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
		return errors.New("no token, or one that cannot go in a header")
	}
	if s.ExpiresAt.IsZero() {
		return errors.New("no expires_at")
	}
	return nil
}

// Read reads and parses the auth file at path. A missing file is os.ErrNotExist; one others can read is
// ErrOpen, and not read.
func Read(path string) (File, error) {
	fh, err := os.Open(path)
	if err != nil {
		return File{}, err
	}
	defer fh.Close()
	fi, err := fh.Stat()
	if err != nil {
		return File{}, err
	}
	if !fi.Mode().IsRegular() {
		return File{}, errors.New("appauth: not a file")
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return File{}, ErrOpen
	}
	b, err := io.ReadAll(io.LimitReader(fh, MaxSize+1))
	if err != nil {
		return File{}, err
	}
	return Parse(b)
}
