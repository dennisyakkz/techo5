// Package glance reads an app's glance file: what the app on the device (feature/app) publishes for
// the home screen to show of it, its agenda and its tasks, in the format docs/app-screen-protocol.md
// fixes ("The glance file"). The app writes it; the daemon only reads, and shows nothing of a file it
// cannot read rather than anything stale.
package glance

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// Format is the glance format this package reads.
const Format = 1

// MaxSize is the largest glance file read: anything bigger is refused.
const MaxSize = 256 << 10

// MaxDays is how many days a glance file holds at most.
const MaxDays = 7

// StaleAfter is how long after it was written a glance file is old: the app is not running, or stuck.
const StaleAfter = 30 * time.Minute

// File is a glance file as read.
type File struct {
	Format    int       `json:"format"`
	App       string    `json:"app"`
	UpdatedAt time.Time `json:"updated_at"`
	SyncedAt  time.Time `json:"synced_at"` // zero when the app never had fresh data
	Offline   bool      `json:"offline"`
	Days      []Day     `json:"days"`
}

// Day is one local day's tasks and agenda.
type Day struct {
	Date   string `json:"date"` // YYYY-MM-DD, local
	Tasks  []Task `json:"tasks"`
	Agenda []Item `json:"agenda"`
}

// Task is one task of a day.
type Task struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	State string `json:"state"` // StateOpen, StateDone or StateWaiting
	Icon  string `json:"icon"`  // a Material Symbols name, as a hint
	Color string `json:"color"` // #RRGGBB, or empty
	// ColorDark is the person's color in the app's dark mode, #RRGGBB, or empty for Color in both.
	ColorDark string `json:"color_dark"`
	Person    string `json:"person"`
}

// The states of a task.
const (
	StateOpen    = "open"
	StateDone    = "done"
	StateWaiting = "waiting" // reported, waiting for a parent's approval
)

// Item is one agenda item of a day.
type Item struct {
	Title  string `json:"title"`
	Start  string `json:"start"` // HH:MM, local, or empty: all day, or with End the last day of a longer item
	End    string `json:"end"`   // HH:MM, or empty
	Person string `json:"person"`
	Color  string `json:"color"` // #RRGGBB, or empty for the device's own
	// ColorDark is the color in the app's dark mode, #RRGGBB, or empty for Color in both.
	ColorDark string `json:"color_dark"`
}

// Ink is the color to draw with in the device's theme, dark saying it is a dark one: the app's color for
// that mode, its light one where it gives no dark one, or empty.
func Ink(light, dark string, darkTheme bool) string {
	if darkTheme && dark != "" {
		return dark
	}
	return light
}

// Until is whether the item is the last day of one that began on an earlier day: no start, and the time
// it ends.
func (it Item) Until() bool { return it.Start == "" && it.End != "" }

// Parse reads a glance file's bytes, and refuses one this package cannot trust: another format, days
// out of order or more than MaxDays, a date or a time that is not one, or a task in no known state.
func Parse(b []byte) (File, error) {
	if len(b) > MaxSize {
		return File{}, fmt.Errorf("glance: %d bytes, more than %d", len(b), MaxSize)
	}
	var f File
	if err := json.Unmarshal(b, &f); err != nil {
		return File{}, fmt.Errorf("glance: %w", err)
	}
	if f.Format != Format {
		return File{}, fmt.Errorf("glance: format %d, not %d", f.Format, Format)
	}
	if f.UpdatedAt.IsZero() {
		return File{}, errors.New("glance: no updated_at")
	}
	if len(f.Days) > MaxDays {
		return File{}, fmt.Errorf("glance: %d days, more than %d", len(f.Days), MaxDays)
	}
	last := ""
	for _, d := range f.Days {
		if _, err := time.Parse(time.DateOnly, d.Date); err != nil {
			return File{}, fmt.Errorf("glance: date %q", d.Date)
		}
		if d.Date <= last {
			return File{}, fmt.Errorf("glance: days not ascending at %s", d.Date)
		}
		last = d.Date
		for _, t := range d.Tasks {
			switch t.State {
			case StateOpen, StateDone, StateWaiting:
			default:
				return File{}, fmt.Errorf("glance: task %q in state %q", t.ID, t.State)
			}
		}
		for _, it := range d.Agenda {
			for _, hm := range []string{it.Start, it.End} {
				if hm != "" {
					if _, err := time.Parse("15:04", hm); err != nil {
						return File{}, fmt.Errorf("glance: time %q", hm)
					}
				}
			}
		}
	}
	return f, nil
}

// Read reads and parses the glance file at path. A missing file is os.ErrNotExist.
func Read(path string) (File, error) {
	fh, err := os.Open(path)
	if err != nil {
		return File{}, err
	}
	defer fh.Close()
	b, err := io.ReadAll(io.LimitReader(fh, MaxSize+1))
	if err != nil {
		return File{}, err
	}
	return Parse(b)
}

// Stale is whether the file is too old at now to show as current.
func (f File) Stale(now time.Time) bool { return now.Sub(f.UpdatedAt) > StaleAfter }

// On is the day that is date's, in date's own location, if the file has it. Never days[0] for today:
// the file may be from before midnight.
func (f File) On(date time.Time) (Day, bool) {
	want := date.Format(time.DateOnly)
	for _, d := range f.Days {
		if d.Date == want {
			return d, true
		}
	}
	return Day{}, false
}

// Times is when an item of day d is, in loc: its start and end, and whether it has no time and so
// takes the whole day. An end before the start is the next day's; an item with a start and no end
// ends when it starts; one with an end and no start (Until) runs from the day's start to its end.
func (it Item) Times(d Day, loc *time.Location) (start, end time.Time, allDay bool) {
	day, err := time.ParseInLocation(time.DateOnly, d.Date, loc)
	if err != nil {
		return time.Time{}, time.Time{}, true
	}
	at := func(hm string) time.Time {
		t, _ := time.Parse("15:04", hm)
		return time.Date(day.Year(), day.Month(), day.Day(), t.Hour(), t.Minute(), 0, 0, loc)
	}
	if it.Until() {
		return day, at(it.End), false
	}
	if it.Start == "" {
		return day, day.AddDate(0, 0, 1), true
	}
	start, end = at(it.Start), at(it.Start)
	if it.End != "" {
		if end = at(it.End); end.Before(start) {
			end = end.AddDate(0, 0, 1)
		}
	}
	return start, end, false
}

// Source is a glance file that is read again when it changes, and no more often than every look: what
// the screen asks for many times a second.
type Source struct {
	Path string
	Look time.Duration // how often the file is looked at; a second when zero

	mu     sync.Mutex
	lookAt time.Time
	mod    time.Time
	size   int64
	file   File
	err    error
}

// Get is the file as last read, and the problem with it: os.ErrNotExist when there is none.
func (s *Source) Get(now time.Time) (File, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	every := s.Look
	if every <= 0 {
		every = time.Second
	}
	if !s.lookAt.IsZero() && now.Sub(s.lookAt) < every && now.After(s.lookAt) {
		return s.file, s.err
	}
	s.lookAt = now
	fi, err := os.Stat(s.Path)
	if err != nil {
		s.mod, s.size, s.file, s.err = time.Time{}, 0, File{}, err
		return s.file, s.err
	}
	if fi.ModTime().Equal(s.mod) && fi.Size() == s.size {
		return s.file, s.err
	}
	s.mod, s.size = fi.ModTime(), fi.Size()
	s.file, s.err = Read(s.Path)
	if s.err != nil {
		s.file = File{}
	}
	return s.file, s.err
}

// Title is a task's or an item's text as one line: what a line break in it would break up.
func Title(s string) string { return strings.Join(strings.Fields(s), " ") }
