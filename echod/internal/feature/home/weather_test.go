package home

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// The screen offers none and the device's own, and a choice is kept.
func TestWeatherChoices(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	f := &Feature{poke: make(chan struct{}, 1)}
	names, cur := f.WeatherChoices()
	if !slices.Equal(names, []string{weatherNone, weatherOwn}) || cur != 1 {
		t.Fatalf("a new device offers %v with %d chosen", names, cur)
	}
	f.ChooseWeather(false)
	if _, cur := f.WeatherChoices(); cur != 0 || config.Get().Home.WeatherOn() || f.WeatherSource() != weatherNone {
		t.Errorf("turned off: chosen %d, on %v, says %q", cur, config.Get().Home.WeatherOn(), f.WeatherSource())
	}
	f.NextWeather()
	if !config.Get().Home.WeatherOn() || f.WeatherSource() != weatherOwn {
		t.Errorf("turned on again: on %v, says %q", config.Get().Home.WeatherOn(), f.WeatherSource())
	}
}
