package hass

import "time"

// The shape the screen draws an agenda in. The agenda is no longer Home Assistant's: it is the app's
// (feature/home buddyplan.go), each person's items a Calendar, each item an Event. These stay here,
// where the screen's code has always found them.

// Calendar is one person's items in the agenda.
type Calendar struct {
	ID, Name string
}

// Event is one item in the agenda. An all-day event starts at midnight on its first day and ends at
// midnight after its last, in the device's time zone.
type Event struct {
	Calendar    string // the calendar's id
	Summary     string
	Description string
	Location    string
	Start, End  time.Time
	AllDay      bool
	// Until is the last day of an event that began on an earlier day, on the day only until End: its
	// Start is the day's start, not when it began.
	Until bool
	// Also is the other calendars the same event is on, shown once.
	Also []string
}
