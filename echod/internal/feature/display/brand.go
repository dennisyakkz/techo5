//go:build !dot

package display

import (
	"image"
	"image/color"

	"github.com/HuskerMinion/techo5/echod/internal/lib/fonts"
	"github.com/HuskerMinion/techo5/echod/internal/lib/palette"
)

// A brand theme is more than the five colors every theme has: the Buddyplan app's look, which the Show
// wears to match the app on its Dashboard (buddyplan-techo5-requests#7). It is drawn flat, as the app
// is: no gradients, highlights or shadows; panels, the header bar and the controls in colors of their
// own (lib/palette.Brand) rather than shaded from the ground; and in the app's fonts.

// brandColors are a brand theme's own colors, beside the five in walnut, amber, cream, dim and ember.
type brandColors struct {
	panel, border, controlBorder  color.RGBA
	header, headerButton          color.RGBA
	primary, onPrimary, pressed   color.RGBA
	errorC, onError, success, ink color.RGBA
}

// brand is the brand theme in force, nil for none: set with the palette (applyTheme), from the
// display's goroutine only, as the palette is.
var brand *brandColors

// brandNamed is the brand theme of a preset's name, nil for a preset that is only its five colors.
func brandNamed(name string) *brandColors {
	b, ok := palette.Brands[name]
	if !ok {
		return nil
	}
	return &brandColors{
		panel: rgb(b.Panel), border: rgb(b.Border), controlBorder: rgb(b.ControlBorder),
		header: rgb(b.Header), headerButton: rgb(b.HeaderButton),
		primary: rgb(b.Primary), onPrimary: rgb(b.OnPrimary), pressed: rgb(b.Pressed),
		errorC: rgb(b.Error), onError: rgb(b.OnError), success: rgb(b.Success), ink: rgb(palette.HeaderWords),
	}
}

// flat is whether surfaces are drawn flat: a brand theme's are.
func flat() bool { return brand != nil }

// brandFont is the font a brand theme draws in, empty for none: the app's pair, Inter for words and Plus
// Jakarta Sans Bold for titles and buttons.
func brandFont() string {
	if brand == nil {
		return ""
	}
	return fonts.Buddyplan
}

// outline is how many of the sheet's line widths a control's outline is: the app's 2 pixels on a brand
// theme, one line elsewhere.
func (r *paint) outline() float64 {
	if flat() {
		return 2
	}
	return 1
}

// controlRule is the color of a control's outline: a brand theme's own, which shows a field at 3:1, or
// the theme's rules.
func (r *paint) controlRule() color.RGBA {
	if flat() {
		return brand.controlBorder
	}
	return ember
}

// flatToggle is a brand theme's switch in track, as the app draws one: the track in primary with the knob
// in primary's words when on; off, the track in the border color with an outline, and a white knob with
// one too, so that it shows on a pale track.
func (r *paint) flatToggle(track image.Rectangle, half int, on bool) int {
	rad := float64(half)
	kh := r.s(13)
	kx := track.Min.X + half
	if on {
		kx = track.Max.X - half
	}
	knob := image.Rect(kx-kh, track.Min.Y+half-kh, kx+kh, track.Min.Y+half+kh)
	if on {
		r.roundFill(track, rad, brand.primary, brand.primary)
		r.roundFill(knob, float64(kh), brand.onPrimary, brand.onPrimary)
		return track.Min.X
	}
	w := r.sk() * 2
	r.roundFill(track, rad, brand.border, brand.border)
	r.roundStroke(track, rad, w, brand.controlBorder)
	r.roundFill(knob, float64(kh), brand.ink, brand.ink)
	r.roundStroke(knob, float64(kh), w, brand.controlBorder)
	return track.Min.X
}

// flatButton is a brand theme's button in b, returning its words' color:
//   - primary: filled in primary, darker while pressed; on the header bar, in the header's button color;
//   - secondary: a panel with a primary outline and primary words;
//   - danger: filled in the error color.
func (r *paint) flatButton(b image.Rectangle, rad float64, style buttonStyle) color.RGBA {
	down := r.pressed(b)
	if down {
		r.press.shown = true
	}
	switch {
	case r.onHeader && style != btnDanger:
		fill := brand.headerButton
		if down {
			fill = away(fill, brand.ink)
		}
		r.roundFill(b, rad, fill, fill)
		return brand.ink
	case style == btnPrimary:
		fill := brand.primary
		if down {
			fill = brand.pressed
		}
		r.roundFill(b, rad, fill, fill)
		return brand.onPrimary
	case style == btnDanger:
		fill := brand.errorC
		if down {
			fill = away(fill, brand.onError)
		}
		r.roundFill(b, rad, fill, fill)
		return brand.onError
	}
	fill := brand.panel
	if down {
		fill = brand.border
	}
	r.roundFill(b, rad, fill, fill)
	r.roundStroke(b, rad, r.sk()*2, brand.primary)
	return brand.primary
}

// away is fill pressed: a step away from its words, darker under pale words and paler under dark ones,
// so the words only read better while a finger is on it.
func away(fill, words color.RGBA) color.RGBA {
	to := color.RGBA{0, 0, 0, 0xff}
	if colorContrast(words, to) > colorContrast(words, color.RGBA{0xff, 0xff, 0xff, 0xff}) {
		to = color.RGBA{0xff, 0xff, 0xff, 0xff}
	}
	return lerp(fill, to, 0.15)
}

// headerBar fills the top of card, its header, in a brand theme's header color, rounded with the card at
// the top and square where it meets the rows.
func (r *paint) headerBar(card image.Rectangle) {
	bar := image.Rect(card.Min.X, card.Min.Y, card.Max.X, card.Min.Y+r.headerH())
	rad := r.cardRad()
	r.roundFill(bar, rad, brand.header, brand.header)
	for y := bar.Max.Y - int(rad) - 1; y < bar.Max.Y; y++ {
		r.span(y, bar.Min.X, bar.Max.X, brand.header)
	}
}
