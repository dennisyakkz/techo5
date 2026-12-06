//go:build !dot && !spot

package display

import (
	"context"
	"image"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/openmeteo"
)

// The keyboard's keys do the same for everything that types on it: a shift makes one capital, symbols
// stay until turned off, a backspace takes a whole character, the limit holds, and Go and Cancel end.
func TestTypeKey(t *testing.T) {
	text, shifted, symbols := "", false, false
	for _, k := range []string{"shift", "a", "b", "space", "symbols", ":", "symbols", "é", "backspace"} {
		if end, _, _ := typeKey(k, &text, &shifted, &symbols, 0); end != "" {
			t.Fatalf("%q ended the typing with %q", k, end)
		}
	}
	if text != "Ab :" || shifted || symbols {
		t.Errorf("typed %q (shifted %v, symbols %v), want \"Ab :\"", text, shifted, symbols)
	}
	if _, typed, _ := typeKey("c", &text, &shifted, &symbols, 4); typed != "" || text != "Ab :" {
		t.Errorf("past the limit: typed %q, text %q", typed, text)
	}
	if _, _, erased := typeKey("backspace", &text, &shifted, &symbols, 0); !erased {
		t.Error("a backspace did not say it erased")
	}
	for _, k := range []string{"join", "cancel"} {
		if end, _, _ := typeKey(k, &text, &shifted, &symbols, 0); end != k {
			t.Errorf("%q ended with %q", k, end)
		}
	}
}

// AskText puts the keyboard up over everything and hands what was typed to whoever asked, once; Cancel
// puts it away and says so.
func TestAskText(t *testing.T) {
	d := &Display{poke: make(chan struct{}, 1)}
	got := make(chan string, 1)
	d.AskText("Town", "Search", "", 0, func(s string) { got <- s }, nil)
	if !d.promptUp() {
		t.Fatal("the keyboard did not come up")
	}
	for _, k := range []string{"shift", "u", "t", "r", "space", "join"} {
		d.promptKey(k)
	}
	select {
	case s := <-got:
		if s != "Utr" {
			t.Errorf("typed %q, want the trimmed \"Utr\"", s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Go handed nothing on")
	}
	if d.promptUp() {
		t.Error("the keyboard stayed up after Go")
	}

	cancelled := make(chan bool, 1)
	d.AskText("Town", "Search", "x", 0, func(string) { t.Error("Cancel handed the text on") }, func() { cancelled <- true })
	d.promptKey("cancel")
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("Cancel was not told")
	}
}

// The Apps category lists the weather with its switch and gear; the gear opens its page, which holds
// every weather setting under its four headings, and the other categories no longer do.
func TestTheWeatherAppPage(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	v := appsCard(sheetView{st: settings{cat: catApps}})
	if len(v.rows) == 0 || v.rows[0].id != "app:weather" || v.rows[0].kind != ctlApp || v.rows[0].button != appGear || !v.rows[0].on {
		t.Fatalf("the Apps card is %+v", v.rows)
	}

	d := &Display{poke: make(chan struct{}, 1)}
	d.rowTap("app:weather", partExtra, 0)
	if d.app != "weather" {
		t.Fatalf("the gear opened %q", d.app)
	}
	page := appsCard(sheetView{st: settings{cat: catApps, app: "weather"}})
	var heads, ids []string
	for _, r := range page.rows {
		if r.kind == ctlHeading {
			heads = append(heads, r.label)
		} else if r.id != "" {
			ids = append(ids, r.id)
		}
	}
	if len(heads) != 4 {
		t.Errorf("headings %q, want General, Location, Look and Sources", heads)
	}
	for _, id := range []string{"weatheron", "units", "weathershow", "place", "weatherfx", "weatherpos", "radarsrc", "alerts"} {
		if !slices.Contains(ids, id) {
			t.Errorf("the weather's page has no %s row: %q", id, ids)
		}
	}
	if len(page.actions) == 0 || page.actions[0].id != "appsback" {
		t.Errorf("no Back on the page: %+v", page.actions)
	}
	d.actionTap("appsback")
	if d.app != "" {
		t.Errorf("Back left %q open", d.app)
	}

	for _, cat := range []category{catDisplay, catGeneral} {
		rows, _ := categoryRows(sheetView{st: settings{cat: cat}})
		for _, r := range rows {
			if slices.Contains([]string{"weather", "weatherfx", "alerts", "radarsrc", "weatherpos"}, r.id) {
				t.Errorf("%s still has the weather's %s row", categoryNames[cat], r.id)
			}
		}
	}

	// The switch turns it off, and on again.
	d.rowTap("app:weather", partMain, 0)
	waitFor(t, func() bool { return !config.Get().Home.WeatherOn() })
	d.rowTap("weatheron", partMain, 0)
	waitFor(t, func() bool { return config.Get().Home.WeatherOn() })

	d.choose("units", 2)
	waitFor(t, func() bool { return config.Get().Home.Units == config.UnitsF })
}

// A place typed on the page is looked up: one found is the device's place at once, more are a list to
// choose from, and none says so.
func TestThePlaceIsTypedOnTheScreen(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	old := findPlace
	t.Cleanup(func() { findPlace = old })
	places := map[string][]openmeteo.Place{
		"Utrecht":   {{Name: "Utrecht, Utrecht, Netherlands", Lat: 52.09, Lon: 5.12, Country: "NL"}},
		"Hengelo":   {{Name: "Hengelo, Overijssel, Netherlands", Lat: 52.27, Lon: 6.79, Country: "NL"}, {Name: "Hengelo, Gelderland, Netherlands", Lat: 52.05, Lon: 6.31, Country: "NL"}},
		"Nowhereia": nil,
	}
	findPlace = func(_ context.Context, where string) ([]openmeteo.Place, error) { return places[where], nil }

	d := &Display{poke: make(chan struct{}, 1)}
	d.sheet, d.cat, d.app = true, catApps, "weather"
	d.rowTap("place", partMain, 0)
	if !d.promptUp() {
		t.Fatal("Search did not bring the keyboard up")
	}

	d.lookUpPlace("Utrecht")
	if p := config.Get().Home.Place; p.Lat != 52.09 || p.Country != "NL" {
		t.Errorf("one found: the place is %+v", p)
	}

	d.lookUpPlace("Hengelo")
	if d.picker != "place" {
		t.Fatalf("two found: the list is %q", d.picker)
	}
	p, ok := pickerFor("place", sheetView{st: settings{placeLook: d.placeLook}})
	if !ok || len(p.opts) != 2 {
		t.Fatalf("the list is %+v", p)
	}
	d.choose("place", 1)
	if p := config.Get().Home.Place; p.Lat != 52.05 {
		t.Errorf("the second chosen: the place is %+v", p)
	}

	d.lookUpPlace("Nowhereia")
	if d.placeLook.problem == "" {
		t.Error("nothing found, and the page does not say so")
	}
}

// Seven categories fit the Show 5's rail above Done, as six did.
func TestTheRailFitsAboveDone(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	r := testRenderer()
	r.settingsPage(catApps, appsCard(sheetView{st: settings{cat: catApps}}), nil, 0)
	var last, done image.Rectangle
	cats := 0
	for _, z := range r.zones {
		switch z.kind {
		case zoneCat:
			cats++
			if z.r.Max.Y > last.Max.Y {
				last = z.r
			}
		case zoneDone:
			done = z.r
		}
	}
	if cats != int(categories) {
		t.Fatalf("%d categories on the rail, want %d", cats, categories)
	}
	if last.Max.Y-r.navGap()/2 > done.Min.Y {
		t.Errorf("the last category reaches %d, Done starts at %d", last.Max.Y, done.Min.Y)
	}
}

// The Landscape list on the weather's page keeps its choice, and the art follows it.
func TestTheLandscapeIsChosen(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	if artSceneNow() != sceneVillage {
		t.Fatal("the village is not the land to begin with")
	}
	d := &Display{poke: make(chan struct{}, 1)}
	d.rowTap("landscape", partMain, 0)
	if d.picker != "landscape" {
		t.Fatalf("a tap opened %q", d.picker)
	}
	d.choose("landscape", 1)
	if artSceneNow() != sceneMountains {
		t.Error("the mountains were chosen, and the art does not draw them")
	}
}
