package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The test binary stands in for an app: copied with a mode appended to its end, it runs as that mode
// when the supervisor starts it (TestMain), so each version is a real ELF program that behaves as told.
const modeMark = "\nAPPMODE:"

func TestMain(m *testing.M) {
	if os.Getenv("TECHO5_APP_SOCKET") != "" {
		os.Exit(actAsApp())
	}
	os.Exit(m.Run())
}

// actAsApp reads the mode at the end of its own file and does it, noting what it was started with.
func actAsApp() int {
	self, _ := os.Executable()
	b, _ := os.ReadFile(self)
	mode := ""
	if i := bytes.LastIndex(b, []byte(modeMark)); i >= 0 {
		mode = strings.TrimSpace(string(b[i+len(modeMark):]))
	}
	data := os.Getenv("TECHO5_APP_DATA")
	note := mode + " rolled_back=" + os.Getenv("TECHO5_APP_ROLLED_BACK") + "\n"
	if share := os.Getenv("TECHO5_APP_SHARE"); share != "" && os.Getenv("TECHO5_APP_PROTOCOL") == strconv.Itoa(Protocol) {
		_ = os.WriteFile(filepath.Join(share, "glance.json"), []byte(`{"format":1}`), 0o644)
	}
	f, _ := os.OpenFile(filepath.Join(data, "runs"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	f.WriteString(note)
	f.Close()
	switch mode {
	case "crash":
		return 3
	case "update":
		// Puts the "good" version at TECHO5_APP_NEW, as an app that downloaded it would, and asks
		// for it.
		if err := writeApp(os.Getenv("TECHO5_APP_NEW"), "good"); err != nil {
			return 4
		}
		return RestartCode
	default:
		time.Sleep(time.Hour)
		return 0
	}
}

// writeApp puts a copy of the test binary that acts as mode at path.
func writeApp(path, mode string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Written beside it and renamed in, as an app should, so nothing starts a half-written file.
	if err := os.WriteFile(path+".part", append(b, []byte(modeMark+mode)...), 0o755); err != nil {
		return err
	}
	return os.Rename(path+".part", path)
}

func testFiles(t *testing.T) Files {
	dir := t.TempDir()
	return Files{Dir: dir, Socket: filepath.Join(dir, "app.sock")}
}

// runs is what the app versions noted, one line a start.
func runs(f Files) []string {
	b, _ := os.ReadFile(filepath.Join(f.Data(), "runs"))
	return strings.Fields(strings.ReplaceAll(string(b), " rolled_back=", "|"))
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("waited for %s", what)
}

func start(t *testing.T, f Files) (*Supervisor, func()) {
	s := &Supervisor{Files: f, TrialFor: 3 * time.Second, LookEvery: 50 * time.Millisecond, StopWithin: time.Second}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.Run(ctx); close(done) }()
	return s, func() { cancel(); <-done }
}

// An app that asks for its new version gets it, and the one it replaced is kept to go back to.
func TestAnUpdateIsPutInPlace(t *testing.T) {
	f := testFiles(t)
	if err := writeApp(f.Current(), "update"); err != nil {
		t.Fatal(err)
	}
	s, stop := start(t, f)
	defer stop()
	waitFor(t, "the good version running", func() bool {
		r := runs(f)
		return len(r) == 2 && strings.HasPrefix(r[1], "good") && s.State() == Running
	})
	if _, err := os.Stat(f.Previous()); err != nil {
		t.Errorf("the version before was not kept: %v", err)
	}
	if _, err := os.Stat(f.New()); err == nil {
		t.Error("the new version was left at app.new")
	}
	if s.Starts() != 2 {
		t.Errorf("%d starts counted, want 2", s.Starts())
	}
	// The share directory was there for it, it was told where, and it could write its glance file.
	if fi, err := os.Stat(f.Share()); err != nil || fi.Mode().Perm() != 0o755 {
		t.Errorf("the share directory: %v %v", fi, err)
	}
	if _, err := os.Stat(f.Glance()); err != nil {
		t.Errorf("no glance file: %v", err)
	}
}

// A new version that stops while on trial is put by, and the one before runs again, told which was
// put by.
func TestANewVersionThatStopsIsRolledBack(t *testing.T) {
	f := testFiles(t)
	if err := writeApp(f.Current(), "good"); err != nil {
		t.Fatal(err)
	}
	if err := writeApp(f.New(), "crash"); err != nil {
		t.Fatal(err)
	}
	bad := sum(f.New())
	_, stop := start(t, f)
	defer stop()
	waitFor(t, "the good version back", func() bool { return len(runs(f)) == 2 })
	r := runs(f)
	if r[0] != "crash|" {
		t.Errorf("first run %q, want the new version", r[0])
	}
	if r[1] != "good|"+bad {
		t.Errorf("second run %q, want the version before, told %s was put by", r[1], bad)
	}
	if sum(f.Bad()) != bad {
		t.Error("the version that stopped was not kept as app.bad")
	}
}

// What is at app.new and is no program is thrown away, and the app that runs is left as it is.
func TestANewVersionThatIsNoProgramIsRefused(t *testing.T) {
	f := testFiles(t)
	if err := writeApp(f.Current(), "good"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.New(), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ok, err := f.promote()
	if ok || err == nil {
		t.Fatalf("promote = %v, %v; want it refused", ok, err)
	}
	if _, err := os.Stat(f.New()); err == nil {
		t.Error("the refused file was left at app.new")
	}
	if checkBinary(f.Current()) != nil {
		t.Error("the app that runs was touched")
	}
}

// With no app there, the supervisor waits, and starts one copied in later.
func TestAnAppCopiedInLaterStarts(t *testing.T) {
	f := testFiles(t)
	s, stop := start(t, f)
	defer stop()
	time.Sleep(100 * time.Millisecond)
	if s.State() != Missing {
		t.Fatalf("state %v with no app, want Missing", s.State())
	}
	if err := writeApp(f.Current(), "good"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the app running", func() bool { return s.State() == Running })
}
