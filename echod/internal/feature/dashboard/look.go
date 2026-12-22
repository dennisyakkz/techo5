//go:build !dot

package dashboard

import "log/slog"

// The screen's look for the app on the device (docs/app-screen-protocol.md, "The look", protocol 6):
// light or dark, as the device's own theme is, in the hello and again whenever it changes. The device's
// settings decide it; the app follows.

// lookProtocol is the first protocol version with the look.
const lookProtocol = 6

// The look's two modes.
const (
	LookLight = "light"
	LookDark  = "dark"
)

// SetLook is the screen saying which look it wears now, dark or not. A change is sent to the app at
// once, when it is connected and speaks the look's version.
func (f *Feature) SetLook(dark bool) {
	mode := LookLight
	if dark {
		mode = LookDark
	}
	f.mu.Lock()
	changed := f.screenLook != mode
	f.screenLook = mode
	s := f.stream
	f.mu.Unlock()
	if !changed || s == nil {
		return
	}
	s.mu.Lock()
	v := s.version
	s.mu.Unlock()
	if v < lookProtocol {
		return
	}
	slog.Info("dashboard: the look sent to the app", "mode", mode)
	f.send(map[string]any{"t": "look", "mode": mode})
}

// lookMode is the look the screen wears, light until it has said.
func (f *Feature) lookMode() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.screenLook == "" {
		return LookLight
	}
	return f.screenLook
}
