package security

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/app"
)

const (
	accessKey  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHD8TFGO3hxbn85EQV6PpKWtoA9r2RMDQwp1Z1MiR7KV someone@desk"
	accessKey2 = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDekQK/lzJW2ohfEa2o8Sp7RjfCeYDVryU67akoQN5vZ"
)

// accessTest puts the app's files and the keys in a temporary directory, the app seen running now.
func accessTest(t *testing.T) app.Files {
	t.Helper()
	dir := t.TempDir()
	files := app.Files{Dir: dir, Socket: filepath.Join(dir, "sock")}
	if err := os.MkdirAll(files.Share(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(files.Alive(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	wasFiles, wasKeys, wasHome, wasClose := accessFiles, KeysDir, HomeSSHDir, closeSessions
	accessFiles, KeysDir, HomeSSHDir = files, filepath.Join(dir, "keys"), filepath.Join(dir, "keys")
	closed := 0
	closeSessions = func() { closed++ }
	t.Cleanup(func() { accessFiles, KeysDir, HomeSSHDir, closeSessions = wasFiles, wasKeys, wasHome, wasClose })
	config.Use(filepath.Join(dir, "state.json"))
	return files
}

func writeAccess(t *testing.T, files app.Files, body string) {
	t.Helper()
	if err := os.WriteFile(files.Access(), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheAccessFile(t *testing.T) {
	files := accessTest(t)
	now := time.Now()
	if a, _ := readAccess(now); a.followed {
		t.Fatal("no file is followed")
	}
	writeAccess(t, files, `{"format":1,"revision":"1","ssh":{"enabled":true,"authorized_keys":["`+accessKey+`","command=\"x\" `+accessKey2+`","`+accessKey2+`"]}}`)
	a, why := readAccess(now)
	if !a.followed || !a.enabled || len(a.keys) != 2 || !strings.Contains(why, "left out") {
		t.Fatalf("a file with a key with options: %+v, %q", a, why)
	}
	writeAccess(t, files, `{"format":1,"ssh":{"enabled":true,"authorized_keys":[`+strings.Repeat(`"`+accessKey+`",`, 11)+`"`+accessKey+`"]}}`)
	if a, _ := readAccess(now); len(a.keys) != 10 {
		t.Fatalf("twelve keys: %d kept", len(a.keys))
	}
	writeAccess(t, files, `{"format":1,"ssh":{`)
	if a, _ := readAccess(now); !a.followed || a.enabled {
		t.Fatalf("a broken file: %+v", a)
	}
	writeAccess(t, files, `{"format":1,"ssh":{"enabled":true,"authorized_keys":["`+accessKey+`"]}}`)
	if a, _ := readAccess(now.Add(25 * time.Hour)); a.followed {
		t.Fatal("followed a day after the app last ran")
	}
	if err := os.WriteFile(files.Void(), []byte(sumOf(t, files.Access())+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if a, _ := readAccess(now); a.followed {
		t.Fatal("followed after a rollback set it aside")
	}
	writeAccess(t, files, `{"format":1,"revision":"2","ssh":{"enabled":true,"authorized_keys":["`+accessKey+`"]}}`)
	if a, _ := readAccess(now); !a.followed {
		t.Fatal("a file written after the rollback is not followed")
	}
}

// While the file is followed the switch shows it and refuses a change, and the keys are the file's;
// once it goes SSH is off and the switch works again, the keys kept.
func TestTheAccessFileDecidesSSH(t *testing.T) {
	files := accessTest(t)
	f := build()
	writeAccess(t, files, `{"format":1,"ssh":{"enabled":true,"authorized_keys":["`+accessKey+`"]}}`)
	f.applyAccess(time.Now())
	if !f.ByApp() || !config.Get().Security.SSH || len(readKeys()) != 1 {
		t.Fatalf("followed: by app %v, ssh %v, keys %v", f.ByApp(), config.Get().Security.SSH, readKeys())
	}
	f.SetSSH(false)
	if !config.Get().Security.SSH {
		t.Fatal("the switch changed what the app decided")
	}
	writeAccess(t, files, `{"format":1,"ssh":{"enabled":false,"authorized_keys":[]}}`)
	f.applyAccess(time.Now())
	if config.Get().Security.SSH || len(readKeys()) != 0 {
		t.Fatalf("off by the app: ssh %v, keys %v", config.Get().Security.SSH, readKeys())
	}
	writeAccess(t, files, `{"format":1,"ssh":{"enabled":true,"authorized_keys":["`+accessKey2+`"]}}`)
	f.applyAccess(time.Now())
	if err := os.Remove(files.Access()); err != nil {
		t.Fatal(err)
	}
	f.applyAccess(time.Now())
	if f.ByApp() || config.Get().Security.SSH || len(readKeys()) != 1 {
		t.Fatalf("gone: by app %v, ssh %v, keys %v", f.ByApp(), config.Get().Security.SSH, readKeys())
	}
}

func sumOf(t *testing.T, path string) string {
	t.Helper()
	return app.SumForTests(path)
}
