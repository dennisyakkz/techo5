//go:build !dot && !spot

package display

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/btaudio"
	"github.com/HuskerMinion/techo5/echod/internal/lib/palette"
)

// The Buddyplan themes on the settings screen and the clock, light and dark, on the Show 8 and the Show
// 5, for looking at beside the app (SHOW_PREVIEW) and for the golden screens.
func TestBrandPreviews(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	keepPalette(t)
	keepPalette(t)
	at := time.Date(2026, 9, 16, 14, 7, 0, 0, time.Local)
	scenes := map[string]scene{
		"settings-display": {now: at, phase: "idle", showSheet: true, sheet: settings{cat: catDisplay, brightness: 70}},
		"settings-sound":   {now: at, phase: "idle", showSheet: true, sheet: settings{cat: catSound, volume: 15, wakeWord: "Okay Nabu"}},
		"settings-connections": {now: at, phase: "idle", showSheet: true, bt: btaudio.State{Available: true, Remembered: "Speaker"},
			sheet: settings{cat: catConnections, wifiName: "Home", address: "192.168.1.50", wifiOK: true}},
		"clock": {now: at, phase: "idle", weather: hassSunny()},
	}
	for _, name := range []string{palette.BuddyplanLight, palette.BuddyplanDark} {
		applyTheme(themes[themeIndex(name)])
		if !flat() {
			t.Fatalf("%s is not drawn as a brand theme", name)
		}
		tag := "brand-light"
		if name == palette.BuddyplanDark {
			tag = "brand-dark"
		}
		for scene, s := range scenes {
			goldenDraw(t, scene+"-"+tag+"-show8", show8Wide, show8High, s)
			goldenDraw(t, scene+"-"+tag+"-show5", showWide, showHigh, s)
		}
	}
	applyTheme(themes[themeIndex("Paper")])
	if flat() {
		t.Fatal("Paper is drawn as a brand theme")
	}
}
