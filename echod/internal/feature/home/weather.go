package home

import (
	"log/slog"
	"slices"

	esphome "github.com/ygelfand/go-esphome-device"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// The weather: the device's own, fetched from Open-Meteo at the place set on its setup page
// (config.Home.Place, own_weather.go), on unless turned off on the screen (General, Weather). Nothing
// about it comes from Home Assistant, and Home Assistant has nothing to set it with.

// weatherNone and weatherOwn are the screen's two choices, as it says them (translated in locale's
// options.go).
const (
	weatherNone = "None"
	weatherOwn  = "This device (Open-Meteo)"
)

// Entities is what the radio is playing and what is played to the device, plus the slideshow's own on
// a device with a screen to show them on, and the camera view's where it can play a camera's stream
// (cameraStreamHere). The weather has none: it runs on the device alone, set on its screen and setup
// page.
func (f *Feature) Entities() []esphome.Entity {
	out := f.entities()
	if cameraStreamHere {
		return out
	}
	return slices.DeleteFunc(out, func(e esphome.Entity) bool { return e == f.cameraSoundSw || e == f.cameraLiveSw })
}

func (f *Feature) entities() []esphome.Entity {
	if hasScreen && !hasLyrics {
		return []esphome.Entity{f.followSel, f.cameraSoundSw, f.cameraLiveSw, f.slideshowSel, f.slideshowOverlaySel, f.slideshowAtSel, f.slideshowIdleNum,
			f.slideshowEveryNum, f.slideshowShuffleSw, f.slideshowSubfoldersSw, f.slideshowArtSw, f.slideshowWholeSw, f.slideshowFolderTxt,
			f.slideshowCaptionSw, f.slideshowWeatherSw, f.slideshowCountdownSw, f.immichFavoritesSw, f.immichPersonTxt, f.immichFromTxt, f.immichToTxt,
			f.radioStationTxt, f.radioArtistTxt, f.radioTitleTxt,
			f.nowSourceTxt, f.nowTitleTxt, f.nowArtistTxt, f.nowAlbumTxt, f.nowStateTxt}
	}
	if hasScreen {
		return []esphome.Entity{f.followSel, f.lyricsSw, f.cameraSoundSw, f.cameraLiveSw, f.slideshowSel, f.slideshowOverlaySel, f.slideshowAtSel, f.slideshowIdleNum,
			f.slideshowEveryNum, f.slideshowShuffleSw, f.slideshowSubfoldersSw, f.slideshowArtSw, f.slideshowWholeSw, f.slideshowFolderTxt,
			f.slideshowPairsSw, f.slideshowCaptionSw, f.slideshowWeatherSw, f.slideshowCountdownSw, f.immichFavoritesSw, f.immichPersonTxt, f.immichFromTxt, f.immichToTxt,
			f.radioStationTxt, f.radioArtistTxt, f.radioTitleTxt,
			f.nowSourceTxt, f.nowTitleTxt, f.nowArtistTxt, f.nowAlbumTxt, f.nowStateTxt}
	}
	return []esphome.Entity{f.radioStationTxt, f.radioArtistTxt, f.radioTitleTxt,
		f.nowSourceTxt, f.nowTitleTxt, f.nowArtistTxt, f.nowAlbumTxt, f.nowStateTxt}
}

// ChooseWeather turns the weather on or off.
func (f *Feature) ChooseWeather(on bool) {
	saved := ""
	if !on {
		saved = config.WeatherOff
	}
	if err := config.Set().Home().Weather(saved); err != nil {
		slog.Warn("home: saving the weather choice failed", "err", err)
		return
	}
	slog.Info("home: weather", "on", on)
	f.mu.Lock()
	f.forecast, f.hourly = nil, nil
	f.mu.Unlock()
	f.wake()
	f.Changed.Emit(struct{}{})
}

// NextWeather turns the weather on if it is off and off if it is on, for the settings sheet.
func (f *Feature) NextWeather() { f.ChooseWeather(!config.Get().Home.WeatherOn()) }

// WeatherSource is the weather as the sheet says it.
func (f *Feature) WeatherSource() string {
	if config.Get().Home.WeatherOn() {
		return weatherOwn
	}
	return weatherNone
}

// WeatherChoices is what the screen's weather list offers, none and the device's own, with the index
// of the one in force.
func (f *Feature) WeatherChoices() (names []string, cur int) {
	if config.Get().Home.WeatherOn() {
		cur = 1
	}
	return []string{weatherNone, weatherOwn}, cur
}
