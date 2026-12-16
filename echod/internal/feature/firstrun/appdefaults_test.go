package firstrun

import (
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// A device just installed gets the app's defaults, once: turning the dashboard off afterwards stays off
// across starts. A device already in use keeps what it has.
func TestANewShowGetsTheAppsDefaultsOnce(t *testing.T) {
	was := appDefaults
	appDefaults = true
	t.Cleanup(func() { appDefaults = was })

	fresh(t)
	Settle()
	c := config.Get()
	if c.Dashboard.Mode != config.DashboardApp || !c.Realtime.FromApp() || !c.Home.Slideshow.Art {
		t.Fatalf("a new device: dashboard %q, realtime %q, weather art %v", c.Dashboard.Mode, c.Realtime.Provider, c.Home.Slideshow.Art)
	}
	if z := zoneSet(); z != AppZone {
		t.Errorf("a new device's time zone: %q", z)
	}
	_ = config.Set().Dashboard().Mode(config.DashboardOff)
	Settle()
	if m := config.Get().Dashboard.Mode; m != config.DashboardOff {
		t.Fatalf("set again at the next start: %q", m)
	}

	fresh(t)
	_ = config.Set().Update().LastVersion("v1.6.29")
	Settle()
	if c := config.Get(); c.Dashboard.Mode != config.DashboardOff || c.Realtime.Provider != "" {
		t.Fatalf("a device in use got them: dashboard %q, realtime %q", c.Dashboard.Mode, c.Realtime.Provider)
	}
	if z := zoneSet(); z != "" {
		t.Errorf("a device in use got a time zone: %q", z)
	}
}

// Only the Show's build gives them.
func TestOnlyTheShowGivesTheAppsDefaults(t *testing.T) {
	was := appDefaults
	appDefaults = false
	t.Cleanup(func() { appDefaults = was })
	fresh(t)
	Settle()
	if m := config.Get().Dashboard.Mode; m != config.DashboardOff {
		t.Fatalf("dashboard %q", m)
	}
}

// A standalone first run asks nothing of Home Assistant, and shows the updates step only while an update
// is ready to install now; it is counted only then too.
func TestAStandaloneFirstRun(t *testing.T) {
	t.Cleanup(StandaloneForTests(true))
	steps = []string{Hello, Language, Wifi, Zone, Name, Updates, Sound, Done} // a Show's, in every build
	fresh(t)

	updateReady(t, "")
	if After(Name) != Sound || Before(Sound) != Name {
		t.Fatalf("with no update ready: after the name %q, before the sound %q", After(Name), Before(Sound))
	}
	if n, of := Number(Sound); n != 5 || of != 5 {
		t.Errorf("the sound check is %d of %d", n, of)
	}
	updateReady(t, "v9.9.9")
	if After(Name) != Updates || Before(Sound) != Updates {
		t.Fatalf("with an update ready: after the name %q, before the sound %q", After(Name), Before(Sound))
	}
	if n, of := Number(Updates); n != 5 || of != 6 {
		t.Errorf("the updates step is %d of %d", n, of)
	}
	for _, s := range steps {
		if s == Home {
			t.Fatal("a standalone first run has a Home Assistant step")
		}
	}
}

// Reaching the time zone turns updates installing by themselves on and looks for one, so the updates step
// can be shown or passed by once the name is set.
func TestAStandaloneFirstRunLooksForAnUpdateEarly(t *testing.T) {
	was := appDefaults
	appDefaults = true
	t.Cleanup(func() { appDefaults = was })
	fresh(t)
	ResetForTests()
	looked := make(chan struct{}, 1)
	wasCheck, wasAuto, wasSet := CheckUpdates, AutoInstall, SetAutoInstall
	auto := false
	CheckUpdates = func() { looked <- struct{}{} }
	AutoInstall = func() bool { return auto }
	SetAutoInstall = func(on bool) { auto = on }
	t.Cleanup(func() { ResetForTests(); CheckUpdates, AutoInstall, SetAutoInstall = wasCheck, wasAuto, wasSet })

	Go(Zone)
	select {
	case <-looked:
	case <-time.After(5 * time.Second):
		t.Fatal("no look for an update at the time zone")
	}
	if !auto {
		t.Error("updates do not install by themselves")
	}
}
