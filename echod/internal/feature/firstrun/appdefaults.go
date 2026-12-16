package firstrun

import (
	"log/slog"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// appDefaults is whether this build gives a device in first run the app's defaults
// (config.FirstRunWriter.AppDefaults): the Show's, which has the app (appdefaults_show.go).
var appDefaults = false

// AppZone is the time zone a standalone Show starts in: the app's households are in the Netherlands.
const AppZone = "Europe/Amsterdam"

// AppLanguage is the screen language a standalone Show starts in.
const AppLanguage = "nl"

// Standalone is whether first run is this fork's, for a device on its own with the app: no Home
// Assistant step, the name step asking for the name and the place (for the weather) rather than a room,
// and updates that always install by themselves, with the updates step shown only when one is ready
// to install now.
func Standalone() bool { return appDefaults }

// skipped is whether first run passes step s by: a standalone updates step with no update ready.
func skipped(s string) bool {
	return appDefaults && s == Updates && Offered() == ""
}

// lookEarly starts the updates step's look for an update as somebody reaches step, in a standalone first
// run: it turns installing by themselves on and looks, on the network the Wi-Fi step joined, while the
// name and the place are being set, so the updates step can be shown, or passed by, once they are done.
func lookEarly(step string) {
	if appDefaults && step == Name {
		ArriveAtUpdates(nil)
	}
}

// setAppDefaults gives a device that first run has, and that has not had them in this first run, the
// app's defaults: once, at the start, so what is chosen afterwards stays. A device already in use is not
// in first run, and keeps what it has.
func setAppDefaults() {
	c := config.Get()
	if !appDefaults || !c.FirstRunPending() || c.FirstRun.AppDefaults {
		return
	}
	if err := config.Set().FirstRun().AppDefaults(); err != nil {
		slog.Warn("saving the app's defaults failed", "err", err)
		return
	}
	// Dutch, with its 24-hour clock, unless a language was chosen already; and the Netherlands' time
	// zone, unless one was chosen on the device already.
	if config.Get().Screen.Language == "" {
		if err := SetLanguage(AppLanguage); err != nil {
			slog.Warn("setting the language failed", "language", AppLanguage, "err", err)
		}
	}
	if !ZoneChosen() {
		if err := SetZone(AppZone); err != nil {
			slog.Warn("setting the time zone failed", "zone", AppZone, "err", err)
		}
	}
	slog.Info("first run: the app's defaults set", "dashboard", config.DashboardApp, "realtime", config.RealtimeApp)
}

// plainSteps is first run's steps before a build's init changed them: a Show's with Home Assistant.
var plainSteps = steps

// StandaloneForTests makes first run this fork's (on) or the project's for the test of another
// package, and returns what puts it back.
func StandaloneForTests(on bool) (undo func()) {
	wasOn, wasSteps := appDefaults, steps
	switch {
	case on && !appDefaults:
		var s []string
		for _, k := range steps {
			if k != Home && k != Zone {
				s = append(s, k)
			}
		}
		steps = s
	case !on && appDefaults:
		steps = plainSteps
	}
	appDefaults = on
	return func() { appDefaults, steps = wasOn, wasSteps }
}
