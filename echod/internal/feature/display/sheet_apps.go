//go:build !dot && !spot

package display

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/home"
	"github.com/HuskerMinion/techo5/echod/internal/lib/openmeteo"
)

// The Apps category: the apps that run on the device on their own, with no Home Assistant, each a row
// with a switch to turn it on and off and, where it has settings, a gear that opens its page. An app's
// page holds every setting it has, under headings, so none of it is spread over the other categories.
// The weather is the first; the next app is a line in deviceApps, its name in appName and appSub, and a page.

// deviceApp is one app on the Apps card.
type deviceApp struct {
	id   string
	on   func() bool
	turn func(on bool)
	page func(sv sheetView) cardView // its settings; nil for an app with none
}

// deviceApps are the apps on the Apps card, in its order.
var deviceApps = []deviceApp{
	{
		id:   "weather",
		on:   func() bool { return config.Get().Home.WeatherOn() },
		turn: func(on bool) { home.Get().ChooseWeather(on) },
		page: weatherAppPage,
	},
}

// appName and appSub are an app's name and the line under it, in the screen's language.
func appName(id string) string {
	switch id {
	case "weather":
		return tr("weather")
	}
	return id
}

func appSub(id string) string {
	switch id {
	case "weather":
		return tr("app_weather_sub")
	}
	return ""
}

// appByID is the app with the id, if there is one.
func appByID(id string) (deviceApp, bool) {
	for _, a := range deviceApps {
		if a.id == id {
			return a, true
		}
	}
	return deviceApp{}, false
}

// appsCard is the Apps category: the list of apps, or the page of the one open.
func appsCard(sv sheetView) cardView {
	if a, ok := appByID(sv.st.app); ok && a.page != nil {
		v := a.page(sv)
		v.actions = append([]headerAction{{id: "appsback", label: tr("ui_back"), style: btnSecondary}}, v.actions...)
		return v
	}
	v := cardView{title: tr("ui_apps"), blurb: tr("ui_apps_blurb")}
	for _, a := range deviceApps {
		v.rows = append(v.rows, settingRow{id: "app:" + a.id, label: appName(a.id), sub: appSub(a.id), kind: ctlApp,
			on: a.on(), button: gearIf(a.page != nil)})
	}
	return v
}

// gearIf is an app row's button: the gear of its settings page, when it has one.
func gearIf(has bool) string {
	if has {
		return appGear
	}
	return ""
}

// appGear marks an app row that opens a page of settings.
const appGear = "gear"

// appRowTap is a tap on an app's row: its switch turns it on or off, its gear (or the row) opens its
// page. It reports whether the row was an app's.
func (d *Display) appRowTap(id string, p part) bool {
	name, ok := strings.CutPrefix(id, "app:")
	if !ok {
		return false
	}
	a, ok := appByID(name)
	if !ok {
		return true
	}
	if p == partMain {
		on := !a.on()
		go a.turn(on)
		return true
	}
	if a.page != nil {
		d.mu.Lock()
		d.app, d.picker, d.cardScroll, d.pickScroll = a.id, "", 0, 0
		d.mu.Unlock()
	}
	return true
}

// appsBack is the Back button on an app's page: the list of apps again.
func (d *Display) appsBack() {
	d.mu.Lock()
	d.app, d.picker, d.cardScroll, d.pickScroll = "", "", 0, 0
	d.mu.Unlock()
}

// weatherAppPage is the weather's settings: on or off and its units, where it is for, how it looks, and
// where it comes from.
func weatherAppPage(sv sheetView) cardView {
	h := config.Get().Home
	v := cardView{title: tr("weather"), blurb: tr("weather_app_blurb")}

	place := settingRow{id: "place", label: tr("weather_place"), sub: tr("web_weather_not_set"), kind: ctlButton, button: tr("ui_search")}
	if h.Place.Set() {
		place.sub = h.Place.Name
	}
	switch look := sv.st.placeLook; {
	case look.busy:
		place.sub = tr("weather_looking_up")
	case look.problem != "":
		place.sub = look.problem
	}

	v.rows = []settingRow{
		{label: tr("ui_general"), kind: ctlHeading},
		{id: "weatheron", label: tr("weather"), sub: tr("shown_with_the_clock"), kind: ctlToggle, on: h.WeatherOn()},
		{id: "units", label: tr("web_weather_temperatures_in"), kind: ctlChoice, value: unitValue(unitIndex(h.Units))},
		{id: "weathershow", label: tr("ui_forecast"), kind: ctlButton, button: tr("ui_show")},

		{label: tr("ui_location"), kind: ctlHeading},
		place,

		{label: tr("look"), kind: ctlHeading},
		{id: "weatherfx", label: tr("weather_animation"), sub: tr("rain_snow_and_storms_move_on_the_forecast"), kind: ctlToggle, on: weatherAnimation.Load()},
		{id: "landscape", label: tr("weather_landscape"), sub: tr("weather_landscape_sub"), kind: ctlChoice, value: landscapeLabels()[landscapeIndex()]},
		{id: "weatherpos", label: tr("ui_weather_position"), sub: tr("ui_the_weather_s_corner_over_the_clock"), kind: ctlChoice, value: optionLabel(weatherPositions[weatherPositionIndex()].label)},

		{label: tr("ui_sources"), kind: ctlHeading},
		{label: tr("ui_forecast"), sub: tr("weather_forecast_source_sub"), kind: ctlValue, value: "Open-Meteo"},
		{id: "radarsrc", label: tr("radar_source"), sub: tr("automatic_uses_the_nws_in_the_lower_48"), kind: ctlChoice, value: optionLabel(home.RadarSourceOptions()[home.RadarSourceIndex()])},
		{id: "alerts", label: tr("weather_alerts"), sub: tr("official_weather_alerts_for_home"), kind: ctlToggle, on: home.AlertsOn()},
	}
	return v
}

// unitChoices are the Temperatures in list's values, in its order.
var unitChoices = []string{"", config.UnitsC, config.UnitsF}

// unitLabels are the Temperatures in list's choices.
func unitLabels() []string {
	return []string{tr("web_weather_units_by_country"), tr("web_weather_celsius"), tr("web_weather_fahrenheit")}
}

// unitValue is a choice as its row shows it: the country's way says only Automatic, which its list
// spells out.
func unitValue(i int) string {
	if i == 0 {
		return tr("option_automatic")
	}
	return unitLabels()[i]
}

// unitIndex is the choice in force.
func unitIndex(u string) int {
	for i, c := range unitChoices {
		if c == u {
			return i
		}
	}
	return 0
}

// landscapeChoices are the Landscape list's values, in its order: the village first, as it is unless
// the mountains are chosen.
var landscapeChoices = []string{"", config.LandscapeMountains}

// landscapeLabels are the Landscape list's choices.
func landscapeLabels() []string {
	return []string{tr("weather_landscape_village"), tr("weather_landscape_mountains")}
}

// landscapeIndex is the choice in force.
func landscapeIndex() int {
	if config.Get().Home.Landscape == config.LandscapeMountains {
		return 1
	}
	return 0
}

// appsPicker is a list of the weather app's own: the units, and the places a lookup found.
func appsPicker(id string, sv sheetView) (pickerView, bool) {
	switch id {
	case "units":
		return pickerView{title: tr("web_weather_temperatures_in"), opts: unitLabels(), cur: unitIndex(config.Get().Home.Units)}, true
	case "landscape":
		return pickerView{title: tr("weather_landscape"), opts: landscapeLabels(), cur: landscapeIndex()}, true
	case "place":
		p := pickerView{title: tr("weather_place"), cur: -1}
		for _, f := range sv.st.placeLook.found {
			p.opts = append(p.opts, f.Name)
		}
		return p, len(p.opts) > 0
	}
	return pickerView{}, false
}

// appsChoose puts a choice from one of the weather app's lists in force; it reports whether it was one.
func (d *Display) appsChoose(id string, i int) bool {
	switch id {
	case "units":
		if i >= 0 && i < len(unitChoices) {
			u := unitChoices[i]
			go func() {
				if err := home.Get().SetUnits(u); err != nil {
					slog.Warn("saving the units failed", "err", err)
				}
			}()
		}
	case "landscape":
		if i >= 0 && i < len(landscapeChoices) {
			if err := config.Set().Home().Landscape(landscapeChoices[i]); err != nil {
				slog.Warn("saving the landscape failed", "err", err)
			}
		}
	case "place":
		d.mu.Lock()
		found := d.placeLook.found
		d.placeLook = placeLookup{}
		d.mu.Unlock()
		if i >= 0 && i < len(found) {
			d.setPlace(found[i])
		}
	default:
		return false
	}
	return true
}

// weatherAppRowTap is a tap on one of the weather app page's own rows; it reports whether it was one.
func (d *Display) weatherAppRowTap(id string) bool {
	switch id {
	case "weatheron":
		on := !config.Get().Home.WeatherOn()
		go home.Get().ChooseWeather(on)
	case "units", "landscape":
		d.openPicker(id)
	case "weathershow":
		d.showSheet(false)
		d.showForecast()
	case "place":
		d.AskText(tr("web_weather_zip_or_town"), tr("ui_search"), "", 60, d.lookUpPlace, nil)
	default:
		return false
	}
	return true
}

// findPlace looks a place up; a variable for the tests.
var findPlace = home.FindPlace

// placeWait is how long a place is looked up for before the page says it could not be.
const placeWait = 20 * time.Second

// lookUpPlace looks up the place typed on the weather app's page: one found is the device's place, more
// are offered to choose from.
func (d *Display) lookUpPlace(where string) {
	if where == "" {
		return
	}
	d.mu.Lock()
	d.placeLook = placeLookup{busy: true, query: where}
	d.mu.Unlock()
	d.wake()

	ctx, cancel := context.WithTimeout(context.Background(), placeWait)
	defer cancel()
	found, err := findPlace(ctx, where)
	look := placeLookup{query: where, found: found}
	switch {
	case err != nil:
		look.problem = fmt.Sprintf(tr("web_weather_could_not_look_up_s"), err.Error())
	case len(found) == 0:
		look.problem = fmt.Sprintf(tr("web_weather_no_place_s"), where)
	}
	d.mu.Lock()
	d.placeLook = look
	// More than one: the list to choose from, while the page it was asked from is still up.
	if len(found) > 1 && d.sheet && d.cat == catApps && d.app == "weather" {
		d.picker, d.pickScroll = "place", 0
	}
	d.mu.Unlock()
	if len(found) == 1 {
		d.mu.Lock()
		d.placeLook = placeLookup{}
		d.mu.Unlock()
		d.setPlace(found[0])
	}
	d.wake()
}

// setPlace keeps a place found as the device's.
func (d *Display) setPlace(p openmeteo.Place) {
	if err := home.Get().SetPlace(p); err != nil {
		slog.Warn("saving the place failed", "err", err)
		d.mu.Lock()
		d.placeLook.problem = err.Error()
		d.mu.Unlock()
	} else {
		d.firstRunPlaceDone()
	}
	d.wake()
}
