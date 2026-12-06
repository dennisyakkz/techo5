//go:build !dot && !spot

package display

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
)

// The last day of an item that began on an earlier day says "until" its end wherever the home screen
// says when an event is, and does not pop up again.
func TestTheLastDayOfALongerItemSaysUntil(t *testing.T) {
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	day := time.Date(2026, 12, 20, 0, 0, 0, 0, time.Local)
	e := hass.Event{Summary: "Weekend away", Start: day, End: day.Add(16 * time.Hour), Until: true}
	want := fmt.Sprintf(tr("ui_cal_until_s"), clockText(e.End))
	if got := eventWhen(e, day); got != want {
		t.Errorf("the pop-up's time is %q, want %q", got, want)
	}
	if got := nextWhen(e, now); got != want {
		t.Errorf("the next-up card says %q, want %q", got, want)
	}
	if d, h := dashWhen(e, now); d != want || h != "" {
		t.Errorf("the Dashboard style says %q %q, want %q", d, h, want)
	}
	if got := duePopups([]hass.Event{e}, day.Add(time.Minute), config.Calendar{Popups: true}, nil); len(got) != 0 {
		t.Errorf("the last day popped up: %v", got)
	}
	if strings.Contains(want, "%") {
		t.Errorf("no text for until: %q", want)
	}
}
