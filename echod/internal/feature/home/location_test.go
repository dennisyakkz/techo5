package home

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/ygelfand/go-esphome-device/api"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/hastate"
)

// Home is the place kept on the device and nothing else: Home Assistant's home zone, even where it
// says where home is, is not asked, and without a place there is no home to center anything on.
func TestHomeIsTheDevicesOwnPlace(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	for _, v := range []struct{ attr, value string }{{"latitude", "39.7"}, {"longitude", "-104.9"}} {
		if err := hastate.Get().Handle(context.Background(), nil,
			&api.HomeAssistantStateResponse{EntityId: "zone.home", Attribute: v.attr, State: v.value}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := homeLocation(); err == nil {
		t.Error("with no place set, home was somewhere")
	}
	if err := config.Set().Home().Place(config.Place{Name: "Somewhere", Lat: 52.1, Lon: 5.1, Country: "NL"}); err != nil {
		t.Fatal(err)
	}
	if lat, lon, err := homeLocation(); err != nil || lat != 52.1 || lon != 5.1 {
		t.Errorf("with a place of its own: %v, %v, %v; want 52.1, 5.1", lat, lon, err)
	}
	if homeCountry() != "NL" {
		t.Errorf("country %q, want the place's", homeCountry())
	}
}
