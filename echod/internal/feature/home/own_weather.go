package home

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
	"github.com/HuskerMinion/techo5/echod/internal/lib/openmeteo"
)

// The device's weather: Open-Meteo at the place kept on the device (config.Home.Place), the only source
// there is (weather.go).

// ownDays is how many days the forecast covers: the page shows five.
const ownDays = 6

// ownStale is how old the device's own reading may be before it is not shown: a device that has lost
// its network should not go on showing the morning's sunshine at night.
const ownStale = 3 * time.Hour

func (f *Feature) refreshOwnWeather() {
	h := config.Get().Home
	if !h.Place.Set() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	now, days, err := openmeteo.Forecast(ctx, h.Place.Lat, h.Place.Lon, h.Fahrenheit(), ownDays)
	if err != nil {
		slog.Warn("home: the device's own weather", "err", err)
		return
	}
	out := make([]hass.Day, len(days))
	for i, d := range days {
		out[i] = hass.Day{When: d.When, Condition: d.Condition, High: d.High, Low: d.Low, HasHigh: true, HasLow: true, Rain: d.Rain}
	}
	hours := make([]hass.Day, len(now.Hours))
	for i, h := range now.Hours {
		hours[i] = hass.Day{When: h.When, Condition: h.Condition, High: h.Temp, HasHigh: true, Rain: -1}
	}
	f.mu.Lock()
	f.own, f.ownAt = now, time.Now()
	f.forecast, f.hourly, f.fetched = out, hours, time.Now()
	f.mu.Unlock()
	f.Changed.Emit(struct{}{})
}

func (f *Feature) ownWeather() Weather {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.ownAt.IsZero() || time.Since(f.ownAt) > ownStale || f.own.Condition == "" {
		return Weather{}
	}
	// Adding zero turns the -0 that rounding -0.4 gives into 0, which is what a thermometer says.
	w := Weather{Condition: f.own.Condition, Temp: fmt.Sprintf("%.0f°", math.Round(f.own.Temp)+0)}
	if f.own.Humidity >= 0 {
		w.Humidity = fmt.Sprintf("%.0f%%", math.Round(f.own.Humidity))
	}
	return w
}

// FindPlace looks a place up by what somebody typed: a town, with its region or country if need be,
// or a postcode. A bare five-digit number is a U.S. ZIP code: without saying so, the lookup finds the
// same number in other countries first.
func FindPlace(ctx context.Context, where string) ([]openmeteo.Place, error) {
	where = strings.TrimSpace(where)
	country := ""
	if len(where) == 5 && strings.IndexFunc(where, func(r rune) bool { return !unicode.IsDigit(r) }) < 0 {
		country = "US"
	}
	return openmeteo.Find(ctx, where, country)
}

// SetPlace keeps p as where the device is, and has its weather, the rain map, the alerts and the sun's
// times follow it now.
func (f *Feature) SetPlace(p openmeteo.Place) error {
	if err := config.Set().Home().Place(config.Place{Name: p.Name, Lat: p.Lat, Lon: p.Lon, Country: p.Country}); err != nil {
		return err
	}
	slog.Info("home: the device's place was set", "place", p.Name, "country", p.Country)
	f.mu.Lock()
	f.forecast, f.hourly = nil, nil
	f.mu.Unlock()
	f.Poke()
	return nil
}

// SetUnits keeps how temperatures are shown (config.UnitsC, UnitsF, or empty for the country's), and
// has the weather fetched again in them.
func (f *Feature) SetUnits(u string) error {
	if err := config.Set().Home().Units(u); err != nil {
		return err
	}
	f.Poke()
	return nil
}
