//go:build !dot && !spot

package display

import (
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/locale"
)

// What the calendar page works out before it draws: the small picture a title earns, how long until an
// event, which events stand side by side on a day's hours, which run as one bar across a week, the
// day's forecast, and the clock's next event. None of it draws, so all of it can be tested by itself.

// keywordIcons are the small pictures put before an event's title, by words in it: the first entry
// with one of its words or phrases in the title wins, so "Dentist appointment" is the tooth. Each is
// matched as whole words, so "Flyers game" is no flight and "Trashy movie night" no trash day, and a
// word that means too many things alone ("practice", "appointment", "picture") only counts in the
// phrase that pins it down. English only, as the rest of the calendar is; one more is a line here.
var keywordIcons = []struct {
	words []string
	icon  string // a Material Design Icons name (lib/mdi)
}{
	{[]string{"birthday", "birthdays", "bday", "b-day"}, "cake-variant"},
	{[]string{"trash", "trash day", "garbage", "recycling", "recycle"}, "trash-can"},
	{[]string{"flight", "flights", "fly to", "flying", "airport"}, "airplane"},
	{[]string{"dentist", "orthodontist", "dental"}, "tooth"},
	{[]string{"doctor", "doctors", "dr", "checkup", "check-up", "physical", "pediatrician"}, "stethoscope"},
	{[]string{"soccer", "soccer practice", "soccer game"}, "soccer"},
	{[]string{"school", "picture day", "parent-teacher", "parent teacher"}, "school"},
	{[]string{"vacation", "holiday", "holidays"}, "beach"},
}

// keywordPlain is keywordIcons' words as plainWords makes them, each between spaces, worked out once.
var keywordPlain = func() [][]string {
	out := make([][]string, len(keywordIcons))
	for i, k := range keywordIcons {
		for _, w := range k.words {
			out[i] = append(out[i], " "+plainWords(w)+" ")
		}
	}
	return out
}()

// keywordIcon is the picture for a title, or "" when none of its words has one.
func keywordIcon(title string) string {
	words := " " + plainWords(title) + " "
	for i, k := range keywordPlain {
		for _, w := range k {
			if strings.Contains(words, w) {
				return keywordIcons[i].icon
			}
		}
	}
	return ""
}

// plainWords is s in lower case with everything but letters and digits made a single space between
// words, so "Parent-teacher night!" is "parent teacher night".
func plainWords(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}), " ")
}

// countdownText is how long until an event that starts at start and ends at end, as its chip says it:
// "now" while it is on, "in 25 min", "in 1 h 30 min", "in 9 h"; "" once it is over. Minutes are counted
// up, so an event a few seconds away is "in 1 min" until it is "now".
func countdownText(now, start, end time.Time) string {
	if !start.After(now) {
		if end.After(now) || end.Equal(start) && now.Sub(start) < time.Minute {
			return tr("ui_cal_now")
		}
		return ""
	}
	m := int(math.Ceil(start.Sub(now).Minutes()))
	h, m := m/60, m%60
	switch {
	case h > 0 && m > 0:
		return fmt.Sprintf(tr("ui_cal_in_h_min"), h, m)
	case h > 0:
		return fmt.Sprintf(tr("ui_cal_in_h"), h)
	}
	return fmt.Sprintf(tr("ui_cal_in_min"), m)
}

// daysCountdown is the countdown to an event starting on another day: "Vacation tomorrow", "Vacation in
// 11 days". days is how many days away it starts, at least one.
func daysCountdown(title string, days int) string {
	if days == 1 {
		return fmt.Sprintf(tr("ui_cal_s_tomorrow"), title)
	}
	return fmt.Sprintf(tr("ui_cal_s_in_days"), title, days)
}

// daysBetween is how many calendar days from a's day to b's, by the dates, whatever the hours.
func daysBetween(a, b time.Time) int {
	da := time.Date(a.Year(), a.Month(), a.Day(), 12, 0, 0, 0, time.Local)
	db := time.Date(b.Year(), b.Month(), b.Day(), 12, 0, 0, 0, time.Local)
	return int(math.Round(db.Sub(da).Hours() / 24))
}

// shortClock is a time in the month's few letters: "9a", "5:30p", or on a 24-hour clock "09:00".
func shortClock(t time.Time) string {
	if clock24.Load() {
		return t.Format("15:04")
	}
	s := t.Format("3")
	if t.Minute() != 0 {
		s = t.Format("3:04")
	}
	if t.Hour() < 12 {
		return s + "a"
	}
	return s + "p"
}

// multiDay is whether an event runs over more than one day: an all-day event of two days or more, or a
// timed one that ends on a later day than it starts (past midnight, a minute after it at least).
func multiDay(e hass.Event) bool {
	if e.AllDay {
		return daysBetween(e.Start, e.End) > 1
	}
	return e.End.After(e.Start) && daysBetween(e.Start, e.End.Add(-time.Minute)) > 0
}

// lastDay is the last day an event is on: an all-day event's end is the day after it.
func lastDay(e hass.Event) time.Time {
	end := e.End
	if e.AllDay || end.After(e.Start) {
		end = end.Add(-time.Minute)
	}
	if end.Before(e.Start) {
		end = e.Start
	}
	return time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.Local)
}

// dayForecast is the forecast's day for day, if it has one.
func dayForecast(days []hass.Day, day time.Time) (hass.Day, bool) {
	for _, d := range days {
		if !d.When.IsZero() && sameDay(d.When.In(time.Local), day) {
			return d, true
		}
	}
	return hass.Day{}, false
}

// highLow is a forecast day's "58° / 41°".
func highLow(d hass.Day) string { return fmt.Sprintf("%.0f° / %.0f°", d.High, d.Low) }

// weatherGlyph is the small icon for a condition beside a calendar's day (lib/mdi), and its color: the
// sun's gold for sun, the rain's blue for rain and snow, gray clouds for the rest, darker on a light
// theme so they read on its ground.
func weatherGlyph(cond string) (string, color.RGBA) {
	cloud, sun, rain := cloudInk(), sunInk(), rainInk()
	switch cond {
	case "sunny":
		return "weather-sunny", sun
	case "clear-night":
		return "weather-night", sun
	case "partlycloudy":
		return "weather-partly-cloudy", cloud
	case home.PartlyCloudyNight:
		return "weather-night-partly-cloudy", cloud
	case "rainy":
		return "weather-rainy", rain
	case "pouring":
		return "weather-pouring", rain
	case "lightning":
		return "weather-lightning", cloud
	case "lightning-rainy":
		return "weather-lightning-rainy", rain
	case "snowy":
		return "weather-snowy", rain
	case "snowy-rainy":
		return "weather-snowy-rainy", rain
	case "hail":
		return "weather-hail", rain
	case "fog":
		return "weather-fog", cloud
	case "windy", "windy-variant":
		return "weather-windy", cloud
	case "exceptional":
		return "alert-circle-outline", sun
	}
	return "weather-cloudy", cloud
}

// nextUpCard is what the clock's next-up card says: the next event, the one after it, and a longer
// countdown to an event of several days coming up.
type nextUpCard struct {
	ev   hass.Event
	then *hass.Event
	big  *hass.Event // an all-day event of two days or more, starting within bigAhead
	days int         // how many days until big starts
	// color and bigColor are ev's and big's calendars' colors.
	color, bigColor color.RGBA
}

const (
	// nextAhead is how far ahead an event can be and still be next up, when it is not today.
	nextAhead = 12 * time.Hour
	// bigAhead is how far ahead an event of several days is counted down to.
	bigAhead = 30
)

// pickNextUp is the card for now, from the events of the coming days, and whether there is one: only
// while a timed event is on, or starts today or within the next nextAhead. One that starts today or
// later comes first; one on since an earlier day (a conference, a night shift) only has the card while
// nothing else does, so it cannot keep it all day.
func pickNextUp(events []hass.Event, now time.Time) (nextUpCard, bool) {
	return pickNextUpWithin(events, now, 0)
}

// pickNextUpWithin is pickNextUp with the "Next up within" choice: within hours ahead, an event that is
// on counting, and 0 the default of today or the next nextAhead.
func pickNextUpWithin(events []hass.Event, now time.Time, within int) (nextUpCard, bool) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	limit := today.AddDate(0, 0, 1)
	if l := now.Add(nextAhead); l.After(limit) {
		limit = l
	}
	if within > 0 {
		limit = now.Add(time.Duration(within) * time.Hour)
	}
	var timed, since []hass.Event // since: on since before today
	var c nextUpCard
	for _, e := range events {
		switch {
		case e.AllDay:
			days := daysBetween(now, e.Start)
			if multiDay(e) && days >= 1 && days <= bigAhead && (c.big == nil || e.Start.Before(c.big.Start)) {
				c.big, c.days = &e, days
			}
		case e.Start.Before(limit) && (e.End.After(now) || !e.End.After(e.Start) && !e.Start.Before(now)):
			if e.Until || e.Start.Before(today) {
				since = append(since, e)
			} else {
				timed = append(timed, e)
			}
		}
	}
	byStart := func(a, b hass.Event) int { return a.Start.Compare(b.Start) }
	slices.SortStableFunc(timed, byStart)
	slices.SortStableFunc(since, byStart)
	timed = append(timed, since...)
	if len(timed) == 0 {
		return nextUpCard{}, false
	}
	c.ev = timed[0]
	if len(timed) > 1 {
		c.then = &timed[1]
	}
	return c, true
}

// nextWhen is when the card says an event is: its start, with its weekday when that is not today, or
// for one on since an earlier day, "until" its end, with the weekday when that is not today either.
func nextWhen(e hass.Event, now time.Time) string {
	at := func(t time.Time) string {
		if sameDay(t, now) {
			return clockText(t)
		}
		return locale.ShortWeekday(t, screenLang()) + " " + clockText(t)
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	if (e.Until || e.Start.Before(today)) && e.End.After(now) {
		return fmt.Sprintf(tr("ui_cal_until_s"), at(e.End))
	}
	return at(e.Start)
}
