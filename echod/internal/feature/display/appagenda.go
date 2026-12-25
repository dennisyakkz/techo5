//go:build !dot && !spot

package display

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"time"

	"golang.org/x/image/font"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/dashboard"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	glancefile "github.com/HuskerMinion/techo5/echod/internal/lib/glance"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/locale"
)

// The home screen's agenda and tasks are the app's (feature/app), from the glance file it publishes
// (feature/home buddyplan.go): the clock's styles, the next-up card and the pop-ups draw them, and a tap
// on any of them opens the app, which shows them in full. The device has no calendar page or to-do
// list of its own.

// agendaDays is how many days of the app's agenda the home screen looks ahead: all the glance file
// holds.
const agendaDays = glancefile.MaxDays

// appAgenda is whether the app shows an agenda here: a glance file to show. A variable for the tests,
// which have no app.
var appAgenda = func() bool { return home.Get().AppName() != "" }

// openAppAgenda puts the app's page up, from a tap on its agenda or its tasks: only where the
// Dashboard is the app's, and the app has something to show.
func (d *Display) openAppAgenda() bool {
	if dashboard.Get().Mode() != config.DashboardApp || !appAgenda() {
		return false
	}
	return d.openDashboard()
}

// openAppPage puts the app's page up for one of its announcements (feature/appsound): as if somebody
// had opened it, so the clock comes back after the Dashboard's usual while. Only where the Dashboard
// is the app's.
func (d *Display) openAppPage() {
	if dashboard.Get().Mode() == config.DashboardApp {
		d.openDashboard()
	}
}

// agendaScene puts the app's tasks for today in the scene, for the styles that list them.
func (d *Display) agendaScene(s *scene, now time.Time) {
	h := home.Get()
	s.tasks, _ = h.Tasks(now)
	s.agendaApp, s.agendaOffline = h.AppName(), h.AppOffline()
}

// agendaTapped is whether p is on the agenda or the tasks the home screen drew: the date under the
// clock, the next-up card, or the Dashboard style's events and tasks.
func (r *renderer) agendaTapped(p image.Point) bool {
	if _, ok := r.nextCardTapped(p); ok {
		return true
	}
	return r.dateTapped(p) || r.nextTapped(p)
}

// agendaEvents is the app's agenda from today through the days it holds, and whether there is one.
func agendaEvents(now time.Time) ([]hass.Event, bool) {
	if !appAgenda() {
		return nil, false
	}
	return home.Get().EventsFrom(now, agendaDays), true
}

// sameDay is whether a and b fall on the same day.
func sameDay(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

// eventWhen is an event's time as a pop-up says it: "All day", "3:00 PM – 4:30 PM", or, for one that
// runs past the day, when it starts or ends beyond it.
func eventWhen(e hass.Event, day time.Time) string {
	if e.AllDay {
		last := e.End.AddDate(0, 0, -1)
		if sameDay(e.Start, last) || !last.After(e.Start) {
			return tr("all_day")
		}
		return fmt.Sprintf(tr("ui_cal_all_day_s"), locale.ShortMonthDay(e.Start, screenLang())+" – "+locale.ShortMonthDay(last, screenLang()))
	}
	if e.Until {
		return untilText(e)
	}
	if !e.End.After(e.Start) {
		return clockText(e.Start)
	}
	from, to := clockText(e.Start), clockText(e.End)
	if !sameDay(e.Start, day) {
		from = locale.ShortMonthDay(e.Start, screenLang()) + " " + from
	}
	if !sameDay(e.End, day) {
		to = locale.ShortMonthDay(e.End, screenLang()) + " " + to
	}
	return from + " – " + to
}

// untilText is the time of the last day of an event that began on an earlier day: "until 4:00 PM".
func untilText(e hass.Event) string { return fmt.Sprintf(tr("ui_cal_until_s"), clockText(e.End)) }

// shownTasks are the day's tasks in the order the home screen lists them: those still to do, the
// ones waiting for approval among them, first, as the app gives them, and those done after.
func shownTasks(tasks []glancefile.Task) []glancefile.Task {
	out := slices.Clone(tasks)
	slices.SortStableFunc(out, func(a, b glancefile.Task) int {
		return cmp.Compare(btoi(a.State == glancefile.StateDone), btoi(b.State == glancefile.StateDone))
	})
	return out
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// taskColor is a task's own color, the app's for the theme's mode, or else the text color.
func taskColor(t glancefile.Task) color.RGBA {
	if c, ok := hexRGB(glancefile.Ink(t.Color, t.ColorDark, darkGround())); ok {
		return c
	}
	return cream
}

// hexRGB is a color written "#rrggbb".
func hexRGB(hex string) (color.RGBA, bool) {
	if len(hex) != 7 || hex[0] != '#' {
		return color.RGBA{}, false
	}
	v, err := strconv.ParseUint(hex[1:], 16, 32)
	if err != nil {
		return color.RGBA{}, false
	}
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}, true
}

// taskLine draws a task on the line whose baseline is y in face, from x to right: its mark, then its
// title. The mark is a ring for a task to do, in its color, amber for one waiting for approval, and a
// filled dot for one done, whose title is quieter.
func (r *renderer) taskLine(t glancefile.Task, x, y, right int, face font.Face) {
	rad := float64(capHeight(face)) * 0.42
	cx, cy := float64(x)+rad, float64(y)-float64(capHeight(face))/2
	ink, title := taskColor(t), cream
	switch t.State {
	case glancefile.StateDone:
		r.fxDisc(cx, cy, rad, ink, 1)
		title = dim
	case glancefile.StateWaiting:
		r.fxRing(cx, cy, rad, float64(r.s(2)), amber)
	default:
		r.fxRing(cx, cy, rad, float64(r.s(2)), ink)
	}
	nx := x + int(2*rad) + r.s(12)
	r.text(face, r.clipTo(face, glancefile.Title(t.Title), right-nx), nx, y, title)
}

// fxRing draws a circle's outline, w wide, as short strokes round it.
func (p *paint) fxRing(cx, cy, rad, w float64, c color.RGBA) {
	const steps = 24
	for i := range steps {
		a0, a1 := 2*math.Pi*float64(i)/steps, 2*math.Pi*float64(i+1)/steps
		p.fxLine(cx+rad*math.Cos(a0), cy+rad*math.Sin(a0), cx+rad*math.Cos(a1), cy+rad*math.Sin(a1), w, c, 1)
	}
}

// agendaHeading is a home screen card's heading with, while the app shows its agenda and tasks
// without its server, "offline" after it.
func agendaHeading(head string, s scene) string {
	if s.agendaOffline {
		return head + "  ·  " + upper(tr("agenda_offline"))
	}
	return head
}

// taskFits is whether a line of tasks with its baseline at y is inside the box and on the screen.
func (r *renderer) taskFits(y int, f font.Face, box image.Rectangle) bool {
	bottom := y + f.Metrics().Descent.Ceil()
	return bottom <= box.Max.Y && bottom <= r.dst.Bounds().Max.Y-r.s(6)
}
