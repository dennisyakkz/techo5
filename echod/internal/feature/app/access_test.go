package app

import (
	"os"
	"path/filepath"
	"testing"
)

// A rollback sets the access file aside, until the app writes another.
func TestARollbackSetsTheAccessFileAside(t *testing.T) {
	dir := t.TempDir()
	f := Files{Dir: dir, Socket: filepath.Join(dir, "sock")}
	for _, d := range []string{filepath.Dir(f.Current()), f.Share()} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{f.Current(), f.Previous()} {
		if err := os.WriteFile(p, []byte("\x7fELF"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(f.Access(), []byte(`{"format":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if f.AccessVoided() {
		t.Fatal("set aside before any rollback")
	}
	if ok, err := f.rollback(); !ok || err != nil {
		t.Fatalf("rollback: %v, %v", ok, err)
	}
	if !f.AccessVoided() {
		t.Fatal("the rollback did not set the access file aside")
	}
	if err := os.WriteFile(f.Access(), []byte(`{"format":1,"revision":"2"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if f.AccessVoided() {
		t.Fatal("a file written after the rollback is still set aside")
	}
}
