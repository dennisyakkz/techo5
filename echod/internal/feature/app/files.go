package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Protocol is the version of docs/app-screen-protocol.md this daemon speaks. It goes up only with a
// change to that document an app could notice.
const Protocol = 7

// OldestProtocol is the oldest version the daemon still speaks: an app that refuses Protocol's hello is
// greeted again with each older one down to this.
const OldestProtocol = 1

// RestartCode is the exit code with which an app says it has put a newer version of itself at
// Files.New and wants it started in its place.
const RestartCode = 75

// maxBinary bounds what is taken as an app: a Go program for the Show is a few tens of MB.
const maxBinary = 128 << 20

// Files is where an app and what it keeps live: Dir on the data partition, which a system update
// leaves alone, and the socket in /run, which goes with every reboot.
type Files struct {
	Dir    string
	Socket string
}

// Device is the Show's own place for its app.
var Device = Files{Dir: "/data/techo5-app", Socket: "/run/techo5-app.sock"}

// Current is the app that runs.
func (f Files) Current() string { return filepath.Join(f.Dir, "bin", "app") }

// New is where an app puts a newer version of itself before it exits with RestartCode.
func (f Files) New() string { return filepath.Join(f.Dir, "bin", "app.new") }

// Previous is the version before Current, kept until a newer one has run for a while.
func (f Files) Previous() string { return filepath.Join(f.Dir, "bin", "app.prev") }

// Bad is a version that did not run and was put by for Previous, kept to be looked at.
func (f Files) Bad() string { return filepath.Join(f.Dir, "bin", "app.bad") }

// Data is the app's own directory, for its settings and whatever it keeps between runs.
func (f Files) Data() string { return filepath.Join(f.Dir, "data") }

// Share is what the app publishes for the daemon to read, the glance file in it: the app writes there,
// and the daemon only reads, but for Announce.
func (f Files) Share() string { return filepath.Join(f.Dir, "share") }

// Glance is the app's glance file, for the home screen's agenda and tasks.
func (f Files) Glance() string { return filepath.Join(f.Share(), "glance.json") }

// Auth is the app's auth file: the logins it shares for its server's services, voice's for one.
func (f Files) Auth() string { return filepath.Join(f.Share(), "auth.json") }

// Access is the app's access file (protocol 5): whether SSH runs and with which keys, set from its
// server (feature/security reads it).
func (f Files) Access() string { return filepath.Join(f.Share(), "access.json") }

// Announce is where the app leaves announcements for the device to play (protocol 7,
// feature/appsound): the one place under Share the daemon writes to, deleting each announcement once
// it is done and leaving a result file in its place.
func (f Files) Announce() string { return filepath.Join(f.Share(), "announce") }

// Alive is touched every minute while the app runs: an access file is followed only while the app has
// run within the last day (feature/security), so a device whose app no longer starts gets its own SSH
// switch back.
func (f Files) Alive() string { return filepath.Join(f.Dir, "alive") }

// Void holds the SHA-256 of the access file as it was when the app was rolled back: that file is no
// longer followed, as if it were gone, until the app writes another.
func (f Files) Void() string { return filepath.Join(f.Dir, "access-void") }

// Log is where what the app writes to its standard output and error goes; Log+".1" is the one before.
func (f Files) Log() string { return filepath.Join(f.Dir, "app.log") }

// errNotAnApp is a file at New that is no program for this device.
var errNotAnApp = errors.New("app: not an ELF program")

// checkBinary refuses what cannot be an app: empty, enormous, or not an ELF file. Which architecture it
// is built for is the app's to get right; a wrong one fails to start and is rolled back.
func checkBinary(path string) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || fi.Size() < 4 || fi.Size() > maxBinary {
		return fmt.Errorf("app: %s is %d bytes, not a program", filepath.Base(path), fi.Size())
	}
	fh, err := os.Open(path)
	if err != nil {
		return err
	}
	defer fh.Close()
	head := make([]byte, 4)
	if _, err := io.ReadFull(fh, head); err != nil {
		return err
	}
	if !bytes.Equal(head, []byte("\x7fELF")) {
		return errNotAnApp
	}
	return nil
}

// promote puts the version at New in Current's place, Current becoming Previous. A New that is no
// program is thrown away and Current kept. It reports whether there was a new version and it is now
// the one that runs.
func (f Files) promote() (bool, error) {
	if _, err := os.Stat(f.New()); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err := checkBinary(f.New()); err != nil {
		_ = os.Remove(f.New())
		return false, err
	}
	if err := os.Chmod(f.New(), 0o755); err != nil {
		return false, err
	}
	if _, err := os.Stat(f.Current()); err == nil {
		if err := os.Rename(f.Current(), f.Previous()); err != nil {
			return false, err
		}
	}
	if err := os.Rename(f.New(), f.Current()); err != nil {
		return false, err
	}
	syncDir(filepath.Dir(f.Current()))
	return true, nil
}

// rollback puts Previous back in Current's place, Current kept as Bad. It reports whether there was a
// version to go back to.
func (f Files) rollback() (bool, error) {
	if _, err := os.Stat(f.Previous()); err != nil {
		return false, nil
	}
	if err := os.Rename(f.Current(), f.Bad()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if err := os.Rename(f.Previous(), f.Current()); err != nil {
		return false, err
	}
	syncDir(filepath.Dir(f.Current()))
	f.voidAccess()
	return true, nil
}

// voidAccess stops the access file the rolled-back version left from being followed: the version back
// in place may not write one, or may not start at all, and the device's own SSH switch is to work again.
func (f Files) voidAccess() {
	s := sum(f.Access())
	if s == "" {
		return
	}
	if err := os.WriteFile(f.Void(), []byte(s+"\n"), 0o600); err != nil {
		slog.Warn("app: could not set the access file aside after the rollback", "err", err)
	}
}

// AccessVoided is whether the access file is the one a rollback set aside.
func (f Files) AccessVoided() bool {
	b, err := os.ReadFile(f.Void())
	if err != nil {
		return false
	}
	s := sum(f.Access())
	return s != "" && strings.TrimSpace(string(b)) == s
}

// AliveSince is when the app was last seen running (Alive), or zero.
func (f Files) AliveSince() time.Time {
	fi, err := os.Stat(f.Alive())
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// touchAlive says the app is running now.
func (f Files) touchAlive() {
	now := time.Now()
	if err := os.Chtimes(f.Alive(), now, now); err != nil {
		if err := os.WriteFile(f.Alive(), nil, 0o600); err != nil {
			slog.Debug("app: could not mark it running", "err", err)
		}
	}
}

// sum is the SHA-256 of the file at path, in hex, or empty if it cannot be read.
func sum(path string) string {
	fh, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer fh.Close()
	h := sha256.New()
	if _, err := io.Copy(h, fh); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

// syncDir has the renames in dir reach the disk, so a power cut after promote or rollback does not leave
// the directory as it was before them with the files as they are after.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
}

// SumForTests is the SHA-256 a rollback keeps of a file (Files.Void), for another package's tests.
func SumForTests(path string) string { return sum(path) }
