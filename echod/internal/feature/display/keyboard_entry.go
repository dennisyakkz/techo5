//go:build !dot && !spot

package display

import (
	"strings"
	"unicode/utf8"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/touch"
	"github.com/HuskerMinion/techo5/echod/internal/lib/safe"
)

// The screen's keyboard, for anything on the device that needs words typed: the Wi-Fi passphrase,
// first run's name and room, the library's search, a streamed page's text field (an app's too), and
// whatever asks with AskText. keyboard (render_wifi.go) draws it and keyAt reads a tap on it; typeKey is
// what a key does to the words, the same for all of them.

// typeKey applies a key, by keyAt's name, to the words typed so far and the keyboard's shift and
// symbols. limit is as many characters as may be typed, 0 for no limit. end is "join" or "cancel" when
// the key ends the typing, which the caller acts on; typed is the character added, and erased whether
// one was taken away, for a caller that passes each key on (dash_keyboard.go).
func typeKey(k string, text *string, shifted, symbols *bool, limit int) (end, typed string, erased bool) {
	switch k {
	case "":
	case "shift":
		*shifted = !*shifted
	case "symbols":
		*symbols = !*symbols
	case "backspace":
		if _, size := utf8.DecodeLastRuneInString(*text); size > 0 {
			*text = (*text)[:len(*text)-size]
			erased = true
		}
	case "cancel", "join":
		end = k
	default:
		if k == "space" {
			k = " "
		}
		if *shifted && !*symbols {
			k = strings.ToUpper(k)
			*shifted = false
		}
		if limit == 0 || utf8.RuneCountInString(*text) < limit {
			*text += k
			typed = k
		}
	}
	return end, typed, erased
}

// textPrompt is the keyboard asked for with AskText, over everything else on the screen until it is
// answered or cancelled. Under Display.mu.
type textPrompt struct {
	up               bool
	title, goLabel   string
	text             string
	shifted, symbols bool
	limit            int
	done             func(string) // with what was typed, trimmed, once Go is pressed
	cancel           func()       // once Cancel is pressed; may be nil
}

// AskText puts the keyboard up over the screen, titled title, with initial typed in the field already and
// the last key labeled goLabel, and calls done with what was typed once that key is pressed, or cancel
// (if not nil) once Cancel is. Either runs on its own goroutine, after the keyboard is put away. limit is
// as many characters as may be typed, 0 for no limit.
func (d *Display) AskText(title, goLabel, initial string, limit int, done func(string), cancel func()) {
	d.mu.Lock()
	d.prompt = textPrompt{up: true, title: title, goLabel: goLabel, text: initial, limit: limit, done: done, cancel: cancel}
	d.mu.Unlock()
	d.wake()
}

// promptUp is whether the keyboard AskText put up is on the screen, taking every tap.
func (d *Display) promptUp() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.prompt.up
}

// promptGesture is a finger on the keyboard AskText put up: a tap is a key, anything else nothing.
func (d *Display) promptGesture(g touch.Gesture) {
	if g.Kind != touch.Tap || d.r == nil {
		return
	}
	d.mu.Lock()
	symbols := d.prompt.symbols
	d.mu.Unlock()
	d.promptKey(d.r.keyAt(g.X, g.Y, symbols))
}

// promptKey is a key pressed on the keyboard AskText put up.
func (d *Display) promptKey(k string) {
	d.mu.Lock()
	p := &d.prompt
	if !p.up {
		d.mu.Unlock()
		return
	}
	end, _, _ := typeKey(k, &p.text, &p.shifted, &p.symbols, p.limit)
	var then func()
	switch end {
	case "join":
		text, done := strings.TrimSpace(p.text), p.done
		*p = textPrompt{}
		if done != nil {
			then = func() { done(text) }
		}
	case "cancel":
		cancel := p.cancel
		*p = textPrompt{}
		then = cancel
	}
	d.mu.Unlock()
	if then != nil {
		safe.Go("keyboard answer", then)
	}
	d.wake()
}

// promptPage draws the keyboard AskText put up, over the whole panel.
func (r *renderer) promptPage(p textPrompt) {
	fillCanvas(r.dst, walnut)
	r.keyboard(p.title, p.text, false, p.shifted, p.symbols, p.goLabel)
}
