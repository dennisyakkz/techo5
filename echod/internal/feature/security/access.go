package security

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/app"
	"github.com/HuskerMinion/techo5/echod/internal/lib/appaccess"
)

// The app's access file (docs/app-screen-protocol.md, "The access file"): while it is followed it alone
// decides whether SSH runs and which keys log in, and the device's own switch and Home Assistant's
// ssh_keys action are refused. It is not followed, as if it were gone, once a rollback of the app set it
// aside (app.Files.AccessVoided) or once the app has not run for aliveFor: a device whose app no longer
// starts gets its own switch back.

// accessFiles is where the app's files are; a variable for the tests.
var accessFiles = app.Device

// aliveFor is how long after the app was last seen running its access file is still followed.
const aliveFor = 24 * time.Hour

// accessPoll is how often the access file is looked at for a change.
const accessPoll = 5 * time.Second

// access is what the access file says, when it is followed.
type access struct {
	followed bool
	enabled  bool
	keys     []string
}

// readAccess reads the access file and says whether it is followed, and what it says. why is said in
// the log when it changes (Feature.access).
func readAccess(now time.Time) (a access, why string) {
	f, there, err := appaccess.Read(accessFiles.Access())
	switch {
	case !there:
		return access{}, "no access file"
	case accessFiles.AccessVoided():
		return access{}, "the access file was set aside by a rollback of the app"
	}
	if since := accessFiles.AliveSince(); since.IsZero() || now.Sub(since) > aliveFor {
		return access{}, "the app has not run for a day; the access file is not followed"
	}
	if err != nil {
		// A file that cannot be read closes the device rather than opening it.
		return access{followed: true}, "the access file cannot be read, so SSH is off: " + err.Error()
	}
	a = access{followed: true, enabled: f.SSH.Enabled}
	var left []string
	for _, line := range f.SSH.AuthorizedKeys {
		one, err := parseKeys(line)
		switch {
		case err != nil || len(one) != 1:
			left = append(left, "not a public key line without options: "+keyLabelOf(line))
		case len(a.keys) >= appaccess.MaxKeys:
			left = append(left, "more than "+strconv.Itoa(appaccess.MaxKeys)+" keys: "+keyLabel(one[0]))
		default:
			a.keys = append(a.keys, one[0])
		}
	}
	why = "the access file, revision " + strconv.Quote(f.Revision)
	if len(left) > 0 {
		why += "; left out: " + strings.Join(left, "; ")
	}
	return a, why
}

// keyLabelOf names a line that is no key, without the whole of it in the log.
func keyLabelOf(line string) string {
	if len(line) > 24 {
		return strconv.Quote(line[:24]) + "…"
	}
	return strconv.Quote(line)
}

// ByApp is whether the app's access file decides SSH now: the device's switch and ssh_keys are refused.
func (f *Feature) ByApp() bool { return f.byApp.Load() }

// applyAccess follows the access file, and gives the device its own switch back when it is no longer
// followed: SSH is stopped then and the switch left off, with the keys the file last set. It runs on the
// SSH loop (settleSSH), before the server is matched to the switch.
func (f *Feature) applyAccess(now time.Time) access {
	a, why := readAccess(now)
	if why != f.accessWhy {
		f.accessWhy = why
		slog.Info("ssh: "+why, "followed", a.followed, "enabled", a.enabled, "keys", len(a.keys))
	}
	was := f.byApp.Swap(a.followed)
	if !a.followed {
		if was {
			slog.Info("ssh: the app no longer decides; SSH is stopped and the device's own switch works again")
			if err := stopSSH(); err != nil {
				slog.Error("ssh: stop failed", "err", err)
			}
			f.mirror(false)
		}
		return a
	}
	if want := a.keys; !slices.Equal(want, readKeys()) {
		adoptManaged()
		if err := writeKeys(want); err != nil {
			slog.Error("ssh: writing the access file's keys failed", "err", err)
		} else {
			slog.Info("ssh: authorized keys set by the app", "count", len(want))
			ensureDropbearSees(want)
		}
		f.Changed.Emit(struct{}{})
	}
	f.mirror(a.enabled)
	if !a.enabled {
		// Off by the app is nothing listening and nobody logged in.
		closeSessions()
	}
	return a
}

// mirror keeps the switch and the setting showing what the app decided.
func (f *Feature) mirror(on bool) {
	if config.Get().Security.SSH == on {
		return
	}
	f.ssh.Set(on)
	if err := config.Set().Security().SSH(on); err != nil {
		slog.Error("saving a setting failed", "setting", "ssh", "err", err)
	}
	f.Changed.Emit(struct{}{})
}

// closeSessions ends every SSH process: the listener and each session, which are its children and
// carry on after it otherwise.
var closeSessions = func() {
	dirs, _ := filepath.Glob("/proc/[0-9]*")
	for _, d := range dirs {
		comm, err := os.ReadFile(filepath.Join(d, "comm"))
		if err != nil || strings.TrimSpace(string(comm)) != "dropbear" {
			continue
		}
		if pid, err := strconv.Atoi(filepath.Base(d)); err == nil && pid > 1 {
			if syscall.Kill(pid, syscall.SIGTERM) == nil {
				slog.Info("ssh: closed by the app's access file", "pid", pid)
			}
		}
	}
}

// accessStamp is what changes when the access file does: its size and time, or nothing for none.
func accessStamp() string {
	fi, err := os.Stat(accessFiles.Access())
	if err != nil {
		return ""
	}
	return strconv.FormatInt(fi.Size(), 10) + "@" + fi.ModTime().String()
}
