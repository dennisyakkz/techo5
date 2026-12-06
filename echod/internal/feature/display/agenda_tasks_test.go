//go:build !dot && !spot

package display

import (
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	glancefile "github.com/HuskerMinion/techo5/echod/internal/lib/glance"
)

// sampleTasks are a day's tasks from the app: two to do, one waiting for approval and one done.
func sampleTasks() []glancefile.Task {
	return []glancefile.Task{
		{ID: "1", Title: "Empty the dishwasher", State: glancefile.StateDone, Color: "#4caf50"},
		{ID: "2", Title: "Feed the cat", State: glancefile.StateOpen, Color: "#2196f3"},
		{ID: "3", Title: "Homework", State: glancefile.StateWaiting},
		{ID: "4", Title: "Tidy the room", State: glancefile.StateOpen},
	}
}

// The done ones go last, the rest keep the app's order.
func TestShownTasksPutTheDoneLast(t *testing.T) {
	var got []string
	for _, task := range shownTasks(sampleTasks()) {
		got = append(got, task.ID)
	}
	if want := []string{"2", "3", "4", "1"}; !slicesEqual(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// The Agenda and the Dashboard draw the app's tasks with its agenda, and a tap on them is one on the
// agenda: it opens the app. The Show 5's Agenda has no room for them under its date. With SHOW_PREVIEW set, each is written there to look at,
// online and offline.
func TestTheClockStylesShowTheAppsTasks(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	dir := os.Getenv("SHOW_PREVIEW")
	for _, kind := range []string{styleAgenda, styleDashboard} {
		for _, size := range []image.Point{{showWide, showHigh}, {show8Wide, show8High}, {skylightWide, skylightHigh}} {
			for _, offline := range []bool{false, true} {
				facts := styleFactsFor("", lookNow)
				facts.kind, facts.chosen = kind, true
				facts.next, facts.calOrder = lookEvents()[:4], lookOrder
				s := scene{now: lookNow, phase: "idle", style: facts, weather: hassSunny(), tasks: sampleTasks(),
					agendaApp: "Planner", agendaOffline: offline}
				r := newRenderer(image.NewRGBA(image.Rect(0, 0, size.X, size.Y)))
				r.draw(s)
				r.weatherMu.Lock()
				at := r.nextAt
				r.weatherMu.Unlock()
				if at.Empty() && (kind != styleAgenda || size.X != showWide) {
					t.Errorf("%s %v: the tasks are no place to tap", kind, size)
				}
				name := "tasks-" + kind
				if offline {
					name += "-offline"
				}
				writePNG(t, dir, name+"-"+itoa(size.X)+".png", r.dst)
			}
		}
	}
}

// The next-up card under the clock and the app's tasks on the Agenda and Dashboard, for the golden
// screens (tools/golden): the card on the Show 5, at night and in Paper on the Show 8; the tasks on the
// Show 8.
func TestAgendaPreviews(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	keepPalette(t)
	t.Cleanup(func() { applyTheme(current()) })
	card := scene{now: lookNow, phase: "idle", weather: hassSunny(), nextUp: lookCard()}
	goldenDraw(t, "clock-next-up-show5", showWide, showHigh, card)
	night := card
	night.nightDim = true
	goldenDraw(t, "clock-next-up-night-show8", show8Wide, show8High, night)
	for _, kind := range []string{styleAgenda, styleDashboard} {
		facts := styleFactsFor("", lookNow)
		facts.kind, facts.chosen = kind, true
		facts.next, facts.calOrder = lookEvents()[:4], lookOrder
		goldenDraw(t, "tasks-"+kind+"-show8", show8Wide, show8High, scene{now: lookNow, phase: "idle", style: facts,
			weather: hassSunny(), tasks: sampleTasks(), agendaApp: "Planner"})
	}
	applyTheme(themes[themeIndex("Paper")])
	goldenDraw(t, "clock-next-up-Paper-show8", show8Wide, show8High, card)
}
