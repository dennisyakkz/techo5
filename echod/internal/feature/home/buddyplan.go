package home

import (
	"context"
	"errors"
	"image/color"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/app"
	"github.com/HuskerMinion/techo5/echod/internal/lib/glance"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
)

// The agenda and the tasks: the app's (feature/app), from the glance file it publishes for the home
// screen (docs/app-screen-protocol.md, "The glance file"). The device has no calendar or to-do list of
// its own: no Home Assistant calendar, no iCal link, no Home Assistant list. A file that is missing,
// cannot be read or is stale is no agenda and no tasks, never older data.
//
// An agenda item is an event on the calendar of the person it is for, so what draws events, the
// clock's styles, the next-up card and the pop-ups, draws them as before; a person's color is the
// color the app gave the items.

// glanceSource is the app's glance file, looked at no more than once a second.
var glanceSource = &glance.Source{Path: app.Device.Glance()}

// calendarVersion counts the changes to the glance file, for a screen that works something out from
// the events to know when to work it out again (CalendarVersion).
var calendarVersion atomic.Uint64

// glanceSeen is the glance file last seen, to tell a change from the same file read again.
var glanceSeen struct {
	sync.Mutex
	updated time.Time
	ok      bool
}

// appGlance is the app's glance file now, if there is one to show: read, and not stale.
func appGlance(now time.Time) (glance.File, bool) {
	f, err := glanceSource.Get(now)
	ok := err == nil && !f.Stale(now)
	glanceSeen.Lock()
	changed := ok != glanceSeen.ok || f.UpdatedAt != glanceSeen.updated
	glanceSeen.ok, glanceSeen.updated = ok, f.UpdatedAt
	glanceSeen.Unlock()
	if changed {
		calendarVersion.Add(1)
		switch {
		case ok:
			slog.Debug("glance: the app's file", "days", len(f.Days), "offline", f.Offline)
		case err != nil && !errors.Is(err, os.ErrNotExist):
			slog.Warn("glance: the app's file is not shown", "err", err)
		}
	}
	return f, ok
}

// glanceLoop has the screen drawn again when the app's glance file changes, or goes stale.
func (f *Feature) glanceLoop(ctx context.Context) {
	for {
		before := calendarVersion.Load()
		appGlance(time.Now())
		if calendarVersion.Load() != before {
			f.Changed.Emit(struct{}{})
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
}

// CalendarVersion is a number that changes whenever the agenda or the tasks change.
func (f *Feature) CalendarVersion() uint64 { return calendarVersion.Load() }

// AppName is the app's name to show with its agenda and tasks, empty when it has none to show.
func (f *Feature) AppName() string {
	g, ok := appGlance(time.Now())
	if !ok {
		return ""
	}
	return g.App
}

// AppOffline is whether the app's agenda and tasks are shown without its server: the last it had.
func (f *Feature) AppOffline() bool {
	g, ok := appGlance(time.Now())
	return ok && g.Offline
}

// personCalendar is the calendar id of the person an item is for; everyone's items are on one.
func personCalendar(person string) string {
	if person == "" {
		return "app:"
	}
	return "app:" + person
}

// Calendars are the people with items in the app's agenda, each a calendar named for them.
func (f *Feature) Calendars() []hass.Calendar {
	g, ok := appGlance(time.Now())
	if !ok {
		return nil
	}
	var list []hass.Calendar
	for _, d := range g.Days {
		for _, it := range d.Agenda {
			id := personCalendar(it.Person)
			if slices.ContainsFunc(list, func(c hass.Calendar) bool { return c.ID == id }) {
				continue
			}
			name := it.Person
			if name == "" {
				name = g.App
			}
			list = append(list, hass.Calendar{ID: id, Name: name})
		}
	}
	return list
}

// CalendarSources is the calendars shown: every person's in the app's agenda; none without one.
func (f *Feature) CalendarSources() []string {
	var ids []string
	for _, c := range f.Calendars() {
		ids = append(ids, c.ID)
	}
	return ids
}

// CalendarColor is the color the app gives a person's items in the device's theme, dark saying it is a
// dark one, if it gives one; mode says the color is the app's own for that theme, which the screen
// draws as it is, rather than its light one standing in on a dark theme.
func (f *Feature) CalendarColor(id string, dark bool) (c color.RGBA, mode, ok bool) {
	g, ok := appGlance(time.Now())
	if !ok {
		return color.RGBA{}, false, false
	}
	for _, d := range g.Days {
		for _, it := range d.Agenda {
			if personCalendar(it.Person) == id {
				if c, ok := hexColor(glance.Ink(it.Color, it.ColorDark, dark)); ok {
					return c, !dark || it.ColorDark != "", true
				}
			}
		}
	}
	return color.RGBA{}, false, false
}

// hexColor is a color written "#rrggbb".
func hexColor(hex string) (color.RGBA, bool) {
	if len(hex) != 7 || hex[0] != '#' {
		return color.RGBA{}, false
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return color.RGBA{}, false
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}, true
}

// EventsOn is the app's agenda items on day, as events, and whether the app's agenda is there to say:
// false without a glance file to show, or for a day it does not hold.
func (f *Feature) EventsOn(day time.Time) ([]hass.Event, bool) {
	g, ok := appGlance(time.Now())
	if !ok {
		return nil, false
	}
	d, ok := g.On(day)
	if !ok {
		return nil, false
	}
	events := make([]hass.Event, 0, len(d.Agenda))
	for _, it := range d.Agenda {
		start, end, allDay := it.Times(d, day.Location())
		events = append(events, hass.Event{Calendar: personCalendar(it.Person), Summary: glance.Title(it.Title), Start: start, End: end, AllDay: allDay, Until: it.Until()})
	}
	return events, true
}

// EventsFrom is the app's agenda items from the day holding from through the days after, as many days
// as the app gives, soonest first, and those of the day before still on at from: the app puts an item
// only on the day it starts, so one from 22:00 to 01:00 is the day before's after midnight.
func (f *Feature) EventsFrom(from time.Time, days int) []hass.Event {
	var events []hass.Event
	day := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	before, _ := f.EventsOn(day.AddDate(0, 0, -1))
	for _, e := range before {
		if e.End.After(from) {
			events = append(events, e)
		}
	}
	for i := range days {
		e, _ := f.EventsOn(day.AddDate(0, 0, i))
		events = append(events, e...)
	}
	return events
}

// Tasks is the app's tasks on day, and whether the app says what they are that day.
func (f *Feature) Tasks(day time.Time) ([]glance.Task, bool) {
	g, ok := appGlance(time.Now())
	if !ok {
		return nil, false
	}
	d, ok := g.On(day)
	if !ok {
		return nil, false
	}
	return d.Tasks, true
}
