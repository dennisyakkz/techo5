//go:build !dot && !spot && !panel

package firstrun

// A Show of this fork is set up for the Buddyplan app and runs on its own: first run gives it the app's
// defaults, asks for the time zone on the language step and for no Home Assistant, and has its updates install by themselves, showing the updates
// step only when one is ready (Standalone).
func init() {
	appDefaults = true
	steps = []string{Hello, Language, Wifi, Name, Updates, Sound, Done}
}
