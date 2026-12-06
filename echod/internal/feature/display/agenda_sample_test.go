//go:build !dot && !spot

package display

import (
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
)

// A made-up week for the home screen's agenda: three people's items, as the app's glance file gives
// them (feature/home buddyplan.go), on a Sunday in October at half past eight, with a trip that runs
// into November.

var lookNow = time.Date(2026, 10, 18, 8, 30, 0, 0, time.Local)

const (
	calFamily = "app:Family"
	calWork   = "app:Work"
	calSchool = "app:School"
)

var lookOrder = []string{calFamily, calWork, calSchool}

func oct(d, h, m int) time.Time { return time.Date(2026, 10, d, h, m, 0, 0, time.Local) }

func octDay(d int) time.Time { return time.Date(2026, 10, d, 0, 0, 0, 0, time.Local) }

func novDay(d int) time.Time { return time.Date(2026, 11, d, 0, 0, 0, 0, time.Local) }

func lookEvents() []hass.Event {
	ev := func(title, cal string, start, end time.Time) hass.Event {
		return hass.Event{Summary: title, Calendar: cal, Start: start, End: end}
	}
	day := func(title, cal string, from, to time.Time) hass.Event {
		return hass.Event{Summary: title, Calendar: cal, Start: from, End: to, AllDay: true}
	}
	return []hass.Event{
		ev("Pumpkin patch", calFamily, oct(18, 10, 0), oct(18, 12, 0)),
		ev("Soccer practice", calSchool, oct(18, 17, 30), oct(18, 19, 0)),
		ev("Soccer practice", calSchool, oct(25, 17, 30), oct(25, 19, 0)),
		ev("Team standup", calWork, oct(19, 9, 0), oct(19, 9, 30)),
		ev("Team standup", calWork, oct(20, 9, 0), oct(20, 9, 30)),
		ev("Team standup", calWork, oct(21, 9, 0), oct(21, 9, 30)),
		ev("Dentist", calFamily, oct(20, 15, 0), oct(20, 16, 0)),
		ev("Quarterly review", calWork, oct(21, 13, 0), oct(21, 15, 0)),
		day("Trash day", calFamily, octDay(21), octDay(22)),
		day("Trash day", calFamily, octDay(28), octDay(29)),
		day("Alex's birthday", calFamily, octDay(22), octDay(23)),
		ev("Parent-teacher night", calSchool, oct(23, 18, 0), oct(23, 20, 0)),
		day("Vacation", calFamily, octDay(29), novDay(4)),
	}
}

// lookCard is the clock's next-up card on the sample week.
func lookCard() *nextUpCard {
	c, _ := pickNextUp(lookEvents(), lookNow)
	c.color = calendarColor(lookOrder, c.ev.Calendar)
	if c.big != nil {
		c.bigColor = calendarColor(lookOrder, c.big.Calendar)
	}
	return &c
}

// calendarScenes are the home screen's frames with the sample week on them, for the stock previews
// (TestShowScenesDraw).
func calendarScenes() map[string]scene {
	return map[string]scene{
		"clock-next-up": {now: lookNow, phase: "idle", weather: hassSunny(), nextUp: lookCard()},
	}
}

// hassSunny is a sunny forecast, for a frame that shows the weather.
func hassSunny() home.Weather { return home.Weather{Condition: "sunny", Temp: "68°"} }
