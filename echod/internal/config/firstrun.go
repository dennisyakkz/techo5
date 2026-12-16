package config

import "github.com/HuskerMinion/techo5/echod/internal/lib/palette"

// FirstRun is how far the device has got with first run (feature/firstrun), the same on every device:
// the step it is on, and whether it is done. Seen says this build has already looked, once, whether the
// device was set up before first run existed (firstrun.Settle); until it has, first run is not pending,
// so a device never sees it before that look, and a test's fresh config never does.
type FirstRun struct {
	Seen bool   `json:"seen,omitempty"`
	Done bool   `json:"done,omitempty"`
	Step string `json:"step,omitempty"`
	// Marked says the marker a gift install or a reset leaves (feature/firstrun) has been acted on: first
	// run went back to its start, once. A restart partway through then keeps its step.
	Marked bool `json:"marked,omitempty"`
	// AppDefaults says the app's defaults (AppDefaults) have been set, once for each first run.
	AppDefaults bool `json:"app_defaults,omitempty"`
}

// FirstRunPending is whether first run still has the device: looked at, and not done. A Show whose
// welcome card was put away before first run existed is done as well.
func (c Config) FirstRunPending() bool {
	return c.FirstRun.Seen && !c.FirstRun.Done && !c.Screen.Welcomed
}

type FirstRunWriter struct{ st *Store }

func (w Writer) FirstRun() FirstRunWriter { return FirstRunWriter(w) }

// Settle records the one look at whether the device was set up already; done says it was.
func (w FirstRunWriter) Settle(done bool) error {
	return w.st.Update(func(c *Config) {
		c.FirstRun.Seen = true
		c.FirstRun.Done = c.FirstRun.Done || done
	})
}

// Step saves the step first run is on.
func (w FirstRunWriter) Step(s string) error {
	return w.st.Update(func(c *Config) { c.FirstRun.Step = s })
}

// Finish puts first run away for good.
func (w FirstRunWriter) Finish() error {
	return w.st.Update(func(c *Config) {
		c.FirstRun = FirstRun{Seen: true, Done: true}
		c.Screen.Welcomed = true
	})
}

// Marked brings first run back to its start for the marker a gift install leaves, whatever the
// settings it left in place say: not done, not welcomed, at the first step, no room.
func (w FirstRunWriter) Marked() error {
	return w.st.Update(func(c *Config) {
		c.FirstRun = FirstRun{Seen: true, Marked: true}
		c.Screen.Welcomed = false
		c.Home.Area = ""
	})
}

// ForSomeoneElse puts every setting back to the defaults, for a device being passed on, with first
// run to do (feature/firstrun.Reset). Only what the daemon was started with stays.
func (w FirstRunWriter) ForSomeoneElse() error {
	return w.st.Update(func(c *Config) {
		device := c.Device
		*c = Defaults()
		c.Device = device
		c.FirstRun = FirstRun{Seen: true}
	})
}

// ClockTapDashboard is Screen.ClockTap for a tap on the clock putting the dashboard up.
const ClockTapDashboard = "dashboard"

// AppDefaults sets what a Show of this fork starts with, so the app works without anything set by hand:
// the app's screen as the Dashboard, opened by a tap on the clock; the first wake word answered by realtime
// voice from the app's server, which needs nothing typed (the app gives its address and login); the
// weather art behind the clock, as the Dutch village; and the app's look, the Buddyplan themes, light.
// Updates install by themselves. Set once, while first run has the device (feature/firstrun), so a device already in use, and what
// anybody chose since, keeps its settings.
func (w FirstRunWriter) AppDefaults() error {
	return w.st.Update(func(c *Config) {
		c.FirstRun.AppDefaults = true
		c.Update.AutoInstall = true // overnight, and never while first run is still to do
		c.Dashboard.Mode = DashboardApp
		c.Screen.ClockTap = ClockTapDashboard
		c.Realtime.Provider = RealtimeApp
		c.Realtime.Key, c.Realtime.Endpoint, c.Realtime.Model, c.Realtime.Voice = "", "", "", ""
		if len(c.Wake.Words) == 0 {
			c.Wake.Words = defaultWords()
		}
		c.Wake.Words[0].Realtime = true
		// The app's look, light as the app starts, dark kept ready for the dark mode.
		c.Screen.LightTheme, c.Screen.Theme, c.Screen.ThemeMode = palette.BuddyplanLight, palette.BuddyplanDark, ThemeModeLight
		c.Home.Slideshow.Mode = SlideshowBackground
		c.Home.Slideshow.Art = true
		c.Home.Landscape = ""
	})
}
