// Package appsound plays the app's announcements (protocol 7, docs/app-screen-protocol.md
// "Announcements"): a short sound of the device's own, a spoken message the app supplies, and the app's
// page brought up, also while the page is not shown and nothing is connected to the app. The app leaves
// each one as a file in share/announce/; the daemon plays them one at a time, oldest first, deletes each
// when it is done and leaves a result file saying whether it was heard.
//
// The device's quiet hours hold for them, as for any sound the device starts by itself, except for the
// ones the app marks alarm: a reminder the caregiver asked to sound in the night is like an alarm
// somebody set, which quiet hours let through. They play at the device's volume, but no lower than a
// notification's chime, so a reminder is heard with the volume turned nearly down.
package appsound

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hook"
)

// Timings and limits, as the protocol states them.
const (
	// every is how often the directory is looked at while nothing is playing.
	every = 500 * time.Millisecond
	// maxWaiting is how many announcements may wait; one beyond is dropped with queue_full.
	maxWaiting = 10
	// maxWait is how long an announcement with no expires_at waits for its turn.
	maxWait = 10 * time.Minute
	// strayAfter is how old a file in the directory that no announcement names gets before it is
	// deleted: audio the app wrote for an announcement it never wrote, or a file it never renamed.
	strayAfter = time.Hour
	// resultsKept is how long a result file the app never read is kept.
	resultsKept = 24 * time.Hour
	// tidyEvery is how often the directory is tidied of those.
	tidyEvery = time.Minute
	// poll is how often a wait looks again whether its turn has come.
	poll = 200 * time.Millisecond
)

// Page fires when an announcement asks for the app's page: the screen (feature/display) puts the
// Dashboard up, as if somebody had opened it.
var Page hook.Hook[struct{}]

// Feature plays the app's announcements.
type Feature struct {
	// Dir is the announce directory (app.Files.Announce).
	Dir string

	// The device, as variables so the tests have none.
	now       func() time.Time
	quiet     func() bool // in the device's quiet hours
	turn      func() bool // the assistant is listening, thinking or speaking
	held      func() bool // something holds the speaker: an answer, an alarm, a call
	pageHere  func() bool // the Dashboard is the app's, so a page can come up
	showPage  func()      // brings the app's page up
	play      func(ctx context.Context, a *announcement, within time.Duration) playOutcome
	sleep     func(ctx context.Context, d time.Duration) bool
	lastTidy  time.Time
	afterEach func() // for the tests: called after each announcement is done
}

// playOutcome is how playing went.
type playOutcome int

const (
	outcomePlayed      playOutcome = iota
	outcomeNeverBegan              // its turn on the speaker did not come in time
	outcomeInterrupted             // stopped part way: the stop word, a turn, an alarm
	outcomeNoSpeaker               // the speaker failed
)

func (f *Feature) Name() string { return "app_sound" }

// Run plays announcements until ctx ends.
func (f *Feature) Run(ctx context.Context) error {
	slog.Info("app announcements: watching", "dir", f.Dir)
	for ctx.Err() == nil {
		if !f.once(ctx) {
			if !f.sleep(ctx, every) {
				break
			}
		}
	}
	return nil
}

// entry is a file waiting in the directory.
type entry struct {
	id  string
	mod time.Time
}

// once handles the oldest announcement waiting, and drops the ones beyond maxWaiting. It reports
// whether there was one.
func (f *Feature) once(ctx context.Context) bool {
	f.tidy()
	waiting := f.waiting()
	if len(waiting) > maxWaiting {
		for _, e := range waiting[maxWaiting:] {
			a, _ := load(f.Dir, e.id)
			f.finish(a, statusDropped, reasonQueueFull, "more than 10 waiting", false)
		}
		waiting = waiting[:maxWaiting]
	}
	if len(waiting) == 0 {
		return false
	}
	f.handle(ctx, waiting[0].id)
	if f.afterEach != nil {
		f.afterEach()
	}
	return true
}

// waiting is the announcements in the directory, oldest first. A .json whose name is no id is deleted:
// there is no result file to give it.
func (f *Feature) waiting() []entry {
	des, err := os.ReadDir(f.Dir)
	if err != nil {
		return nil
	}
	var out []entry
	for _, de := range des {
		id, ok := announcementID(de.Name())
		if !ok || !de.Type().IsRegular() {
			continue
		}
		if !idPattern.MatchString(id) {
			slog.Warn("app announcements: a file whose name is no id, deleted", "name", de.Name())
			_ = os.Remove(filepath.Join(f.Dir, de.Name()))
			continue
		}
		fi, err := de.Info()
		if err != nil {
			continue
		}
		out = append(out, entry{id: id, mod: fi.ModTime()})
	}
	slices.SortFunc(out, func(a, b entry) int {
		if c := a.mod.Compare(b.mod); c != 0 {
			return c
		}
		return strings.Compare(a.id, b.id)
	})
	return out
}

// handle takes the announcement id in and plays it, or drops, expires or refuses it, and finishes it.
func (f *Feature) handle(ctx context.Context, id string) {
	a, err := load(f.Dir, id)
	if err != nil {
		var r *refusal
		if !errors.As(err, &r) {
			if errors.Is(err, fs.ErrNotExist) {
				return // gone meanwhile: the app took it back
			}
			r = &refusal{reason: reasonBadJSON, detail: err.Error()}
		}
		f.finish(a, statusRefused, r.reason, r.detail, false)
		return
	}

	picked := f.now()
	deadline, why := picked.Add(maxWait), reasonWaited
	if !a.expires.IsZero() && a.expires.Before(deadline) {
		deadline, why = a.expires, reasonPastExpiresAt
	}
	if !a.expires.IsZero() && !picked.Before(a.expires) {
		f.finish(a, statusExpired, reasonPastExpiresAt, "", false)
		return
	}
	sounds := a.sound != "" || len(a.voice) > 0

	if f.quiet() && a.priority != priorityAlarm {
		page := false
		if a.priority == priorityNormal && a.page {
			page = f.bringPage()
		}
		if sounds || a.priority == priorityLow {
			f.finish(a, statusDropped, reasonQuiet, "", page)
		} else {
			f.finish(a, statusPlayed, "", "", page)
		}
		return
	}
	if a.priority == priorityLow && (f.turn() || f.held()) {
		f.finish(a, statusDropped, reasonBusy, "", false)
		return
	}

	// Wait for the assistant to be done: a turn holds the speaker only while it answers, and an
	// announcement must not talk into somebody's question either.
	for f.turn() {
		if !f.now().Before(deadline) {
			f.finish(a, statusExpired, why, "", false)
			return
		}
		if !f.sleep(ctx, poll) {
			return // the daemon stops: the file stays, to be played when it is back
		}
	}

	page := false
	if a.page {
		page = f.bringPage()
	}
	if !sounds {
		f.finish(a, statusPlayed, "", "", page)
		return
	}
	within := max(deadline.Sub(f.now()), time.Millisecond)
	out := f.play(ctx, a, within)
	if ctx.Err() != nil {
		return // the daemon stops: the file stays, to be played when it is back
	}
	switch out {
	case outcomePlayed:
		f.finish(a, statusPlayed, "", "", page)
	case outcomeNeverBegan:
		f.finish(a, statusExpired, why, "", page)
	case outcomeInterrupted:
		f.finish(a, statusDropped, reasonInterrupted, "", page)
	default:
		f.finish(a, statusDropped, reasonNoSpeaker, "", page)
	}
}

// bringPage puts the app's page up, where the Dashboard is the app's, and reports whether it did.
func (f *Feature) bringPage() bool {
	if !f.pageHere() {
		return false
	}
	f.showPage()
	return true
}

// result is the file the daemon leaves for the app in an announcement's place.
type result struct {
	Format int    `json:"format"`
	ID     string `json:"id"`
	Status string `json:"status"`
	Reason string `json:"reason"`
	Page   bool   `json:"page"`
	At     string `json:"at"`
}

// finish deletes the announcement and its speech, and leaves the result in their place.
func (f *Feature) finish(a *announcement, status, reason, detail string, page bool) {
	if a.speech != "" {
		_ = os.Remove(filepath.Join(f.Dir, a.speech))
	}
	_ = os.Remove(filepath.Join(f.Dir, a.id+".json"))

	b, _ := json.Marshal(result{Format: format, ID: a.id, Status: status, Reason: reason, Page: page, At: f.now().Format(time.RFC3339)})
	tmp := filepath.Join(f.Dir, "."+resultName(a.id)+".part")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o644); err == nil {
		err = os.Rename(tmp, filepath.Join(f.Dir, resultName(a.id)))
		if err != nil {
			_ = os.Remove(tmp)
			slog.Warn("app announcements: no result file", "id", a.id, "err", err)
		}
	} else {
		slog.Warn("app announcements: no result file", "id", a.id, "err", err)
	}

	attrs := []any{"id", a.id, "status", status, "priority", a.priority, "sound", a.sound, "speech_s", float64(len(a.voice)) / speaker.VoiceRate, "page", page}
	if reason != "" {
		attrs = append(attrs, "reason", reason)
	}
	if detail != "" {
		attrs = append(attrs, "detail", detail)
	}
	if status == statusRefused {
		slog.Warn("app announcement", attrs...)
	} else {
		slog.Info("app announcement", attrs...)
	}
}

// tidy deletes what no announcement will come for: files nothing names after strayAfter, and result
// files the app never read after resultsKept.
func (f *Feature) tidy() {
	now := f.now()
	if now.Sub(f.lastTidy) < tidyEvery {
		return
	}
	f.lastTidy = now
	des, err := os.ReadDir(f.Dir)
	if err != nil {
		return
	}
	named := map[string]bool{}
	for _, de := range des {
		if _, ok := announcementID(de.Name()); ok {
			var w wire
			if b, err := readSmall(filepath.Join(f.Dir, de.Name()), maxFile); err == nil && json.Unmarshal(b, &w) == nil && w.Speech != "" {
				named[w.Speech] = true
			}
		}
	}
	for _, de := range des {
		name := de.Name()
		if _, ok := announcementID(name); ok || named[name] {
			continue
		}
		fi, err := de.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		keep := strayAfter
		if strings.HasSuffix(name, ".result.json") {
			keep = resultsKept
		}
		if now.Sub(fi.ModTime()) > keep {
			_ = os.Remove(filepath.Join(f.Dir, name))
		}
	}
}
