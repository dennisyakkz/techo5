package home

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/lib/glance"
)

// useGlance points the agenda at a glance file with these days, written now.
func useGlance(t *testing.T, now time.Time, days string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "glance.json")
	body := fmt.Sprintf(`{"format":1,"app":"Planner","updated_at":%q,"days":[%s]}`, now.Format(time.RFC3339), days)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	was := glanceSource
	glanceSource = &glance.Source{Path: path}
	t.Cleanup(func() { glanceSource = was })
}

// An item that runs past midnight is only on the day it starts, and is still in the agenda after
// midnight until it ends; the day before's that are over are not.
func TestAnItemPastMidnightStaysUntilItEnds(t *testing.T) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	yesterday := today.AddDate(0, 0, -1)
	useGlance(t, now, fmt.Sprintf(`
		{"date":%q,"agenda":[{"title":"Dinner","start":"18:00","end":"19:00"},{"title":"Party","start":"22:00","end":"01:00"}]},
		{"date":%q,"agenda":[{"title":"School","start":"08:30"}]}`,
		yesterday.Format(time.DateOnly), today.Format(time.DateOnly)))

	f := &Feature{}
	names := func(from time.Time) string {
		var got []string
		for _, e := range f.EventsFrom(from, 2) {
			got = append(got, e.Summary)
		}
		return fmt.Sprint(got)
	}
	if got := names(today.Add(30 * time.Minute)); got != "[Party School]" {
		t.Errorf("at 00:30 %s, want the party still on and today's", got)
	}
	if got := names(today.Add(2 * time.Hour)); got != "[School]" {
		t.Errorf("at 02:00 %s, want only today's", got)
	}
}

// An item of more than a day is on each day it covers: the last of them until its end, the person's
// color the one for the theme.
func TestALongerItemEndsOnItsLastDay(t *testing.T) {
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	useGlance(t, now, fmt.Sprintf(`{"date":%q,"agenda":[{"title":"Weekend away","start":null,"end":"16:00","person":"Person A","color":"#2B6CB0","color_dark":"#90CDF4"}]}`,
		today.Format(time.DateOnly)))
	f := &Feature{}
	events, ok := f.EventsOn(today)
	if !ok || len(events) != 1 {
		t.Fatalf("got %v %v", events, ok)
	}
	if e := events[0]; !e.Until || e.AllDay || e.End.Hour() != 16 {
		t.Errorf("the last day is %+v, want until 16:00", e)
	}
	if c, mode, ok := f.CalendarColor("app:Person A", true); !ok || !mode || c != (color.RGBA{0x90, 0xCD, 0xF4, 255}) {
		t.Errorf("dark: %v %v %v", c, mode, ok)
	}
	if c, mode, ok := f.CalendarColor("app:Person A", false); !ok || !mode || c != (color.RGBA{0x2B, 0x6C, 0xB0, 255}) {
		t.Errorf("light: %v %v %v", c, mode, ok)
	}
}
