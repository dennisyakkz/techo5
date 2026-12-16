package appaccess

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRead(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "access.json")
	if _, there, err := Read(p); there || err != nil {
		t.Fatalf("no file: there %v, err %v", there, err)
	}
	write := func(s string) {
		if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"format":1,"revision":"7","ssh":{"enabled":true,"authorized_keys":["ssh-ed25519 AAAA test"]}}`)
	f, there, err := Read(p)
	if !there || err != nil || !f.SSH.Enabled || len(f.SSH.AuthorizedKeys) != 1 || f.Revision != "7" {
		t.Fatalf("a good file: %+v, there %v, err %v", f, there, err)
	}
	for _, bad := range []string{`{"format":2,"ssh":{"enabled":true}}`, `{not json`, ``} {
		write(bad)
		if f, there, err := Read(p); !there || err == nil || f.SSH.Enabled {
			t.Errorf("%q: %+v, there %v, err %v", bad, f, there, err)
		}
	}
}
