package glance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The protocol's example reads as written: nulls are empty, unknown fields are passed over, and the
// days are found by their date.
func TestTheExampleReads(t *testing.T) {
	f, err := Read("testdata/format1.json")
	if err != nil {
		t.Fatal(err)
	}
	if f.App != "Buddyplan" || f.Offline || f.SyncedAt.IsZero() || len(f.Days) != 2 {
		t.Fatalf("read %+v", f)
	}
	loc := time.FixedZone("CET", 3600)
	d, ok := f.On(time.Date(2026, 12, 6, 23, 0, 0, 0, loc))
	if !ok || len(d.Tasks) != 2 || d.Tasks[1].State != StateWaiting || d.Tasks[0].Person != "" {
		t.Fatalf("the 6th: %+v", d)
	}
	start, end, all := d.Agenda[0].Times(d, loc)
	if all || start.Hour() != 10 || start.Minute() != 30 || end.Hour() != 12 {
		t.Errorf("10:30 to 12:00 is %v to %v (all day %v)", start, end, all)
	}
	if _, _, all := d.Agenda[1].Times(d, loc); !all || d.Agenda[1].Color != "" {
		t.Error("an item with no time is not all day")
	}
	next, _ := f.On(time.Date(2026, 12, 7, 8, 0, 0, 0, loc))
	if s, e, _ := next.Agenda[0].Times(next, loc); e.Day() != 8 || !e.After(s) {
		t.Errorf("22:00 to 06:00 ends %v", e)
	}
	if _, ok := f.On(time.Date(2026, 12, 9, 8, 0, 0, 0, loc)); ok {
		t.Error("a day not in the file was found")
	}
	if f.Stale(f.UpdatedAt.Add(29*time.Minute)) || !f.Stale(f.UpdatedAt.Add(31*time.Minute)) {
		t.Error("stale is not at 30 minutes")
	}
}

// A file that cannot be trusted is refused, whole.
func TestABadFileIsRefused(t *testing.T) {
	good, _ := os.ReadFile("testdata/format1.json")
	for name, b := range map[string]string{
		"another format": strings.Replace(string(good), `"format": 1`, `"format": 2`, 1),
		"no JSON":        "{",
		"days backwards": strings.Replace(string(good), `"date": "2026-12-07"`, `"date": "2026-12-05"`, 1),
		"no date":        strings.Replace(string(good), `"date": "2026-12-07"`, `"date": "tomorrow"`, 1),
		"a bad state":    strings.Replace(string(good), `"state": "open"`, `"state": "half"`, 1),
		"a bad time":     strings.Replace(string(good), `"start": "10:30"`, `"start": "half past ten"`, 1),
		"no updated_at":  strings.Replace(string(good), `"updated_at"`, `"written_at"`, 1),
		"too big":        string(good) + strings.Repeat(" ", MaxSize),
	} {
		if _, err := Parse([]byte(b)); err == nil {
			t.Errorf("%s: read", name)
		}
	}
}

// The source reads the file again once it changes, and has nothing once it is gone.
func TestTheSourceFollowsTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "glance.json")
	s := &Source{Path: path, Look: time.Nanosecond}
	now := time.Now()
	if _, err := s.Get(now); !os.IsNotExist(err) {
		t.Errorf("no file: %v", err)
	}
	good, _ := os.ReadFile("testdata/format1.json")
	if err := os.WriteFile(path, good, 0o644); err != nil {
		t.Fatal(err)
	}
	if f, err := s.Get(now.Add(time.Second)); err != nil || f.App != "Buddyplan" {
		t.Errorf("written: %+v %v", f, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	_ = os.Chtimes(path, later, later)
	if f, err := s.Get(now.Add(2 * time.Second)); err == nil || f.App != "" {
		t.Errorf("broken: %+v %v", f, err)
	}
	_ = os.Remove(path)
	if _, err := s.Get(now.Add(3 * time.Second)); !os.IsNotExist(err) {
		t.Errorf("removed: %v", err)
	}
}
