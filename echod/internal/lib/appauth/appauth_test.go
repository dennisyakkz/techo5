package appauth

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const good = `{"format":1,"app":"Planner","voice":{"url":"wss://planner.example/api/voice/realtime","token":"tok-123","expires_at":"2026-12-08T15:00:00+01:00"}}`

func write(t *testing.T, body string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

// The protocol's example reads, and its token is good until a little before it expires.
func TestAnAuthFileReads(t *testing.T) {
	f, err := Read(write(t, good, 0o600))
	if err != nil {
		t.Fatal(err)
	}
	if f.App != "Planner" || f.Voice == nil || f.Voice.Token != "tok-123" || f.Voice.URL != "wss://planner.example/api/voice/realtime" {
		t.Fatalf("read %+v", f)
	}
	exp := f.Voice.ExpiresAt
	if !f.Voice.Valid(exp.Add(-time.Minute)) || f.Voice.Valid(exp.Add(-10*time.Second)) || f.Voice.Valid(exp.Add(time.Hour)) {
		t.Error("valid is not until Margin before it expires")
	}
	var none *Service
	if none.Valid(time.Now()) {
		t.Error("no service is valid")
	}
}

// A file others can read is not read, and one that cannot be trusted is refused; the token is never in
// what is said about it.
func TestABadAuthFileIsRefused(t *testing.T) {
	if _, err := Read(write(t, good, 0o644)); !errors.Is(err, ErrOpen) {
		t.Errorf("a file others can read: %v", err)
	}
	if _, err := Read(filepath.Join(t.TempDir(), "none.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no file: %v", err)
	}
	for name, body := range map[string]string{
		"another format": strings.Replace(good, `"format":1`, `"format":2`, 1),
		"plain ws":       strings.Replace(good, "wss://", "ws://", 1),
		"https":          strings.Replace(good, "wss://", "https://", 1),
		"no token":       strings.Replace(good, `"tok-123"`, `""`, 1),
		"two lines":      strings.Replace(good, `"tok-123"`, `"tok\r\nX-Evil: 1"`, 1),
		"no expiry":      strings.Replace(good, `,"expires_at":"2026-12-08T15:00:00+01:00"`, "", 1),
		"not JSON":       `{"format":1,"voice":{"token":"tok-123"`,
	} {
		_, err := Parse([]byte(body))
		if err == nil {
			t.Errorf("%s: read", name)
		} else if strings.Contains(err.Error(), "tok-123") || strings.Contains(err.Error(), "Evil") {
			t.Errorf("%s: the token is in the error: %v", name, err)
		}
	}
	if f, err := Parse([]byte(`{"format":1,"app":"Planner"}`)); err != nil || f.Voice != nil {
		t.Errorf("a file with no voice: %+v %v", f, err)
	}
}

// Printed or logged, a service never shows its token.
func TestTheTokenIsNeverPrinted(t *testing.T) {
	f, err := Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	slog.New(slog.NewTextHandler(&b, nil)).Info("voice", "service", *f.Voice, "ptr", f.Voice)
	for _, s := range []string{fmt.Sprint(*f.Voice), fmt.Sprintf("%v %+v", f.Voice, *f.Voice), b.String()} {
		if strings.Contains(s, "tok-123") {
			t.Errorf("the token is in %q", s)
		}
	}
}
