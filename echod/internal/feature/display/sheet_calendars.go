//go:build !dot

package display

import (
	"slices"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
)

// The event pop-ups' rows: the agenda's items are the app's (feature/home buddyplan.go), so there is no
// choosing of calendars here, only whether an item coming up pops up over the screen, and how.

// calendarsDone is a list's last entry when it stays open for several choices.
func calendarsDone() string { return tr("done") }

// The pop-up rows: on or off, and when they are on, how early, the chime, and all-day events.

var (
	popupLeadLabels = []string{"As it starts", "5 minutes before", "10 minutes before", "15 minutes before",
		"30 minutes before", "1 hour before"}
	popupLeads      = []int{0, 5, 10, 15, 30, 60}
	popupAllDayOpts = []string{"In the morning", "Never"}
)

func popupLeadIndex() int {
	lead := config.Get().Calendar.PopupLead()
	for i, m := range popupLeads {
		if m == lead {
			return i
		}
	}
	return slices.Index(popupLeads, config.PopupDefaultBefore)
}

func popupAllDayIndex() int {
	if config.Get().Calendar.PopupAllDayNever {
		return 1
	}
	return 0
}

// calendarRows are the pop-up rows, once the app shows an agenda.
func calendarRows() []settingRow {
	c := config.Get().Calendar
	if !hasCalendarPopups || home.Get().AppName() == "" {
		return nil
	}
	rows := []settingRow{{id: "calpop", label: tr("ui_event_pop_ups"), sub: tr("ui_an_event_coming_up_over_the_screen"),
		kind: ctlToggle, on: c.Popups}}
	if !c.Popups {
		return rows
	}
	return append(rows,
		settingRow{id: "calpopwhen", label: tr("pop_up"), kind: ctlChoice, value: popupLeadLabels[popupLeadIndex()]},
		settingRow{id: "calpopsound", label: tr("ui_pop_up_chime"), sub: tr("ui_silent_at_night_and_in_quiet_hours"), kind: ctlToggle, on: !c.PopupSilent},
		settingRow{id: "calpopallday", label: tr("all_day_events"), kind: ctlChoice, value: popupAllDayOpts[popupAllDayIndex()]},
	)
}
