// Package appaccess reads the app's access file: whether the device's SSH server runs and with which
// keys, as the app's server sets it, in the format docs/app-screen-protocol.md fixes ("The access
// file", protocol 5). The app writes it; the daemon only reads it (feature/security applies it).
package appaccess

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
)

// Format is the access format this package reads.
const Format = 1

// MaxSize is the largest access file read.
const MaxSize = 64 << 10

// MaxKeys is how many keys a file may give; the ones after are left out.
const MaxKeys = 10

// File is an access file as read.
type File struct {
	Format   int    `json:"format"`
	Revision string `json:"revision"`
	SSH      SSH    `json:"ssh"`
}

// SSH is the file's SSH server: on or off, and the public keys that may log in as root.
type SSH struct {
	Enabled        bool     `json:"enabled"`
	AuthorizedKeys []string `json:"authorized_keys"`
}

// ErrFormat is a file in a format this package does not read.
var ErrFormat = errors.New("appaccess: not format 1")

// Read reads the file at path. there is false when there is none. A file that is there but cannot be
// read, is too large, does not parse, or is in another format gives an error with there true: the
// caller treats it as SSH off, so a broken file closes the device rather than opening it.
func Read(path string) (f File, there bool, err error) {
	fh, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return File{}, false, nil
	}
	if err != nil {
		return File{}, true, err
	}
	defer fh.Close()
	b, err := io.ReadAll(io.LimitReader(fh, MaxSize+1))
	if err != nil {
		return File{}, true, err
	}
	if len(b) > MaxSize {
		return File{}, true, fmt.Errorf("appaccess: larger than %d bytes", MaxSize)
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return File{}, true, fmt.Errorf("appaccess: %w", err)
	}
	if f.Format != Format {
		return File{}, true, ErrFormat
	}
	return f, true, nil
}
