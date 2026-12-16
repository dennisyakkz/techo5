package config

import (
	"path/filepath"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/lib/palette"
)

func TestTheAppDefaults(t *testing.T) {
	Use(filepath.Join(t.TempDir(), "state.json"))
	_ = Set().Realtime().Set("openai", "", "gpt-x", "marin", 0)
	_ = Set().Realtime().SetKey("sk-test")
	if err := Set().FirstRun().AppDefaults(); err != nil {
		t.Fatal(err)
	}
	c := Get()
	switch {
	case !c.FirstRun.AppDefaults:
		t.Error("not marked as set")
	case !c.Update.AutoInstall:
		t.Error("updates do not install by themselves")
	case c.Dashboard.Mode != DashboardApp || c.Screen.ClockTap != ClockTapDashboard:
		t.Errorf("dashboard %q, clock tap %q", c.Dashboard.Mode, c.Screen.ClockTap)
	case !c.Realtime.FromApp() || c.Realtime.Key != "" || c.Realtime.Model != "" || !c.Wake.Words[0].Realtime:
		t.Errorf("realtime %+v, first wake word on it %v", c.Realtime, c.Wake.Words[0].Realtime)
	case c.Home.Slideshow.Mode != SlideshowBackground || !c.Home.Slideshow.Art || c.Home.Landscape != "":
		t.Errorf("slideshow %+v, landscape %q", c.Home.Slideshow, c.Home.Landscape)
	case c.Screen.ThemeFor(true) != palette.BuddyplanLight || c.Screen.ThemeFor(false) != palette.BuddyplanDark || c.Screen.ThemeMode != ThemeModeLight:
		t.Errorf("themes %q / %q, mode %q", c.Screen.LightTheme, c.Screen.Theme, c.Screen.ThemeMode)
	case c.Wake.Words[0].ID != DefaultWakeID:
		t.Errorf("first wake word %q", c.Wake.Words[0].ID)
	}
}
