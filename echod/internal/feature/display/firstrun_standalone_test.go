//go:build !dot && !spot

package display

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/firstrun"
	"github.com/HuskerMinion/techo5/echod/internal/lib/openmeteo"
	"github.com/HuskerMinion/techo5/echod/internal/lib/palette"
)

// standaloneFirstRun is a Show with this fork's first run, its look the Buddyplan one.
func standaloneFirstRun(t *testing.T) (*Display, *frFake) {
	t.Helper()
	d, f := firstRunDisplay(t, true, false)
	t.Cleanup(firstrun.StandaloneForTests(true))
	return d, f
}

// A standalone first run has no Home Assistant step, and its name step asks for the place the weather
// is for, found with the weather's own search; finding it comes back to the step.
func TestAStandaloneFirstRunAsksForTheNameAndThePlace(t *testing.T) {
	d, _ := standaloneFirstRun(t)
	if hasFirstRunStep(frHome) {
		t.Fatal("a standalone first run asks for Home Assistant")
	}
	old := findPlace
	t.Cleanup(func() { findPlace = old })
	findPlace = func(context.Context, string) ([]openmeteo.Place, error) {
		return []openmeteo.Place{{Name: "Springfield", Country: "US", Lat: 1, Lon: 2}}, nil
	}
	setStep(t, frName)
	v := d.firstRunView(time.Now())
	if frRoomsShown(v) || v.place != "" {
		t.Fatalf("the name step: rooms %v, place %q", frRoomsShown(v), v.place)
	}
	if b := firstRunButtons(v); len(b) != 1 || b[0].act != "filled" {
		t.Fatalf("the name step's buttons: %+v", b)
	}
	tapPlaceField(d)
	d.mu.Lock()
	sheet, app, prompt := d.sheet, d.app, d.prompt.up
	d.mu.Unlock()
	if !sheet || app != "weather" || !prompt || d.firstRunActive() {
		t.Fatalf("Search place: sheet %v, app %q, keyboard %v", sheet, app, prompt)
	}
	d.mu.Lock()
	d.prompt.text = "Springfield"
	d.mu.Unlock()
	d.promptKey("join")
	waitFor(t, func() bool { return config.Get().Home.Place.Name == "Springfield" && d.firstRunActive() })
	if v := d.firstRunView(time.Now()); v.place != "Springfield" || firstRunStep() != frName {
		t.Fatalf("back: place %q, step %q", v.place, firstRunStep())
	}
}

// Putting the search away comes back to the name step too.
func TestAStandaloneFirstRunPlaceSearchCancelled(t *testing.T) {
	d, _ := standaloneFirstRun(t)
	setStep(t, frName)
	tapPlaceField(d)
	d.promptKey("cancel")
	waitFor(t, d.firstRunActive)
}

// The updates step is passed by with no update ready, and offers Install now with one.
func TestAStandaloneFirstRunUpdates(t *testing.T) {
	d, f := standaloneFirstRun(t)
	if got := stepAfter(frName); got != frSound {
		t.Fatalf("no update ready: after the name %q", got)
	}
	f.get(func() { f.offered = "v9.9.9" })
	if got := stepAfter(frName); got != frUpdates {
		t.Fatalf("an update ready: after the name %q", got)
	}
	setStep(t, frUpdates)
	d.firstRunView(time.Now())
	waitFor(t, firstrun.UpdatesChecked)
	var auto bool
	f.get(func() { auto = f.auto })
	if !auto {
		t.Fatal("updates do not install by themselves")
	}
	tapButton(t, d, "install")
	waitFor(t, func() (done bool) { f.get(func() { done = f.installs == 1 }); return })
	if v := d.firstRunView(time.Now()); !v.installing || len(firstRunButtons(v)) != 0 {
		t.Fatalf("installing: %v, buttons %+v", v.installing, firstRunButtons(v))
	}

	// Back on the step with nothing ready (after the install's restart): it goes on by itself.
	d.mu.Lock()
	d.firstRun.install = time.Time{}
	d.mu.Unlock()
	f.get(func() { f.offered = "" })
	d.firstRunView(time.Now())
	if firstRunStep() != frSound {
		t.Fatalf("nothing ready: still on %q", firstRunStep())
	}
}

// The standalone steps in the Buddyplan look; with SHOW_PREVIEW set, each is written there to look at.
func TestAStandaloneFirstRunDraws(t *testing.T) {
	previewFont(t)
	dir := os.Getenv("SHOW_PREVIEW")
	at := time.Date(2026, 11, 7, 9, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		step string
		set  func(d *Display, f *frFake)
	}{
		{"language", frLanguage, nil},
		{"name", frName, nil},
		{"name-missing", frName, func(d *Display, f *frFake) { d.firstRun.missing = "place" }},
		{"name-place", frName, func(d *Display, f *frFake) {
			_ = config.Set().Home().Place(config.Place{Name: "Springfield", Lat: 1, Lon: 2})
		}},
		{"updates", frUpdates, func(d *Display, f *frFake) {
			f.offered = "v1.7.0"
			firstrun.ArriveAtUpdates(nil)
			for !firstrun.UpdatesChecked() {
				time.Sleep(time.Millisecond)
			}
		}},
		{"updates-installing", frUpdates, func(d *Display, f *frFake) {
			f.offered = "v1.7.0"
			firstrun.ArriveAtUpdates(nil)
			for !firstrun.UpdatesChecked() {
				time.Sleep(time.Millisecond)
			}
			d.firstRun.install = at
		}},
	} {
		d, f := standaloneFirstRun(t)
		keepPalette(t)
		applyTheme(themes[themeIndex(palette.BuddyplanLight)])
		setStep(t, c.step)
		if c.set != nil {
			c.set(d, f)
		}
		for _, p := range []struct {
			tag  string
			w, h int
		}{{"", show8Wide, show8High}, {"-show5", showWide, showHigh}} {
			img := image.NewRGBA(image.Rect(0, 0, p.w, p.h))
			newRenderer(img).firstRun(scene{now: at}, d.firstRunView(at))
			if dir != "" {
				savePreview(t, filepath.Join(dir, "firstrun-standalone-"+c.name+p.tag+".png"), img)
			}
		}
	}
}

func savePreview(t *testing.T, path string, img image.Image) {
	t.Helper()
	{
		out, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(out, img); err != nil {
			t.Fatal(err)
		}
		if err := out.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func tapPlaceField(d *Display) {
	_, place, _ := d.r.frFieldRects()
	frTapIn(d, place)
}

// Next on the name step goes on only with a name and a place, and says which is missing.
func TestAStandaloneFirstRunNeedsANameAndAPlace(t *testing.T) {
	d, _ := standaloneFirstRun(t)
	setStep(t, frName)
	tapButton(t, d, "filled")
	if v := d.firstRunView(time.Now()); firstRunStep() != frName || v.missing != "name" {
		t.Fatalf("no name: step %q, missing %q", firstRunStep(), v.missing)
	}
	config.Started(config.Device{Name: "Kitchen Show"})
	tapButton(t, d, "filled")
	if v := d.firstRunView(time.Now()); firstRunStep() != frName || v.missing != "place" {
		t.Fatalf("no place: step %q, missing %q", firstRunStep(), v.missing)
	}
	name, _, _ := d.r.frFieldRects()
	frTapIn(d, name)
	if v := d.firstRunView(time.Now()); v.typing != "name" {
		t.Fatalf("the name field: typing %q", v.typing)
	}
	d.firstRunKey("cancel")
	_ = config.Set().Home().Place(config.Place{Name: "Springfield", Lat: 1, Lon: 2})
	if v := d.firstRunView(time.Now()); v.missing != "" {
		t.Fatalf("a place set: still missing %q", v.missing)
	}
	tapButton(t, d, "filled")
	if firstRunStep() == frName {
		t.Fatal("a name and a place: still on the name step")
	}
}

// The standalone language step: the language and the time zone open the settings' lists over first run,
// which come back once put away; the clock is a choice of two.
func TestAStandaloneFirstRunLanguageStep(t *testing.T) {
	d, _ := standaloneFirstRun(t)
	h24, bare := clock24.Load(), noAMPM.Load()
	t.Cleanup(func() { clock24.Store(h24); noAMPM.Store(bare) }) // the screens drawn after this test
	if hasFirstRunStep(frZone) {
		t.Fatal("a standalone first run has a time zone step of its own")
	}
	setStep(t, frLanguage)
	rows := d.r.frLangRows()
	for _, c := range []struct {
		row    image.Rectangle
		picker string
	}{{rows[0], "screenlang"}, {rows[2], "timezone"}} {
		frTapIn(d, c.row)
		d.mu.Lock()
		sheet, picker := d.sheet, d.picker
		d.mu.Unlock()
		if !sheet || picker != c.picker {
			t.Fatalf("a tap for %s: sheet %v, list %q", c.picker, sheet, picker)
		}
		d.mu.Lock()
		d.picker = ""
		d.mu.Unlock()
		d.firstRunPickerDone()
		if !d.firstRunActive() {
			t.Fatalf("first run did not come back from %s", c.picker)
		}
	}
	clock := d.r.frClockRects(rows[1])
	frTapIn(d, clock[1])
	if config.Get().Screen.Clock24 {
		t.Fatal("12 hours left the clock at 24")
	}
	frTapIn(d, clock[0])
	if !config.Get().Screen.Clock24 {
		t.Fatal("24 hours left the clock at 12")
	}
	if b := firstRunButtons(d.firstRunView(time.Now())); len(b) != 1 || b[0].act != "next" {
		t.Fatalf("the language step's buttons: %+v", b)
	}
}
