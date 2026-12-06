//go:build !dot && !spot

package display

import (
	"image"
	"image/color"
	"strings"
	"time"

	"golang.org/x/image/font"

	"github.com/HuskerMinion/techo5/echod/internal/lib/hass"
)

// The pieces the calendar's views share: the theme's washes and an event's fill, an icon set by its
// middle, the countdown chip, the Day, Week and Month switch, the calendars' chips, and a day's weather.

// calWash is the ground with a little light laid over it, a little dark on a light theme: the shade of
// a box on the page, a for how much (as white at that alpha would be over a dark ground).
func calWash(a int) color.RGBA {
	if dark() {
		return lerp(walnut, color.RGBA{255, 255, 255, 255}, float64(a)/255)
	}
	return lerp(walnut, color.RGBA{60, 40, 20, 255}, float64(a)/255*0.9)
}

// evFill is an event's box in its calendar's color c: the color at half on a dark theme, a pale tint
// of it on a light one, so the words over it read in the text color either way.
func evFill(c color.RGBA) color.RGBA {
	if dark() {
		return color.RGBA{c.R / 2, c.G / 2, c.B / 2, 255}
	}
	return lerp(c, color.RGBA{255, 255, 255, 255}, 0.62)
}

// calFade is c faded toward the ground by t: a day that is over, a calendar turned off.
func calFade(c color.RGBA, t float64) color.RGBA { return lerp(c, walnut, t) }

// evSub is the second line's color on an event's box: the text color, a little toward the box.
func evSub(c color.RGBA) color.RGBA { return lerp(cream, evFill(c), 0.3) }

// timeInk is the start time of an event in the month, in its calendar's color: deeper on a light
// theme, by half, where the amber, the green and the teal were 3.4:1 on a day's box at 18 pixels.
func timeInk(c color.RGBA) color.RGBA {
	if dark() {
		return c
	}
	return lerp(c, color.RGBA{0, 0, 0, 255}, 0.5)
}

// calendarReads is how well a calendar's color c reads where the calendar draws it, as the contrasts
// readableCalendarColor holds a color picked in Home Assistant to: its mark on the ground and on a box,
// the words on its event's box and on its chip, and the start time in the month on a day's box and on
// today's.
func calendarReads(c color.RGBA) []float64 {
	box, today := calWash(10), lerp(walnut, amber, 0.12)
	return []float64{colorContrast(c, walnut), colorContrast(c, box), colorContrast(cream, evFill(c)),
		colorContrast(cream, chipFill(c)), colorContrast(timeInk(c), box), colorContrast(timeInk(c), today)}
}

// chipFill is a shown calendar's chip in its color c: the ground with a little of the color in it.
func chipFill(c color.RGBA) color.RGBA {
	if dark() {
		return lerp(walnut, c, 0.28)
	}
	return lerp(walnut, c, 0.35)
}

// mdiAt draws an icon with its middle at cx, cy, size tall in the Show 5's pixels as mdiIcon takes it.
func (r *renderer) mdiAt(name string, cx, cy, size int, c color.RGBA) {
	px := r.s(size)
	r.mdiIcon(name, cx-px/2, cy-px/2, size, c)
}

// countChip draws a countdown chip with its right edge at right, around cy, in f: filled in the accent
// for the next event, a box of the page's shade for the rest. It says where its left edge is. On the
// accent its words are onAccent's, as every pill's on the calendar are: the ground color read on a
// preset's accent, and a custom theme's accent can be as pale as its ground.
func (r *renderer) countChip(text string, right, cy int, filled bool, f font.Face) int {
	w := r.width(f, text) + r.s(20)
	h := r.s(26)
	if f != r.micro {
		h = r.s(30)
	}
	// Taller with larger words, so they stay inside it: at 150% the figures stood out of a chip of 26.
	h = max(h, capHeight(f)+r.s(10))
	b := image.Rect(right-w, cy-h/2, right, cy-h/2+h)
	fill, ink := calWash(22), cream
	if filled {
		fill, ink = amber, onAccent()
	}
	r.roundRect(b, h/2, fill)
	r.text(f, text, b.Min.X+r.s(10), cy+capHeight(f)/2, ink)
	return b.Min.X
}

// chipGap is the room between two chips.
func (r *renderer) chipGap(inLine bool) int {
	if inLine {
		return r.s(6)
	}
	return r.s(8)
}

// calWrap breaks a title into lines no wider than w, as wrap does, and after a hyphen too, so
// "Parent-teacher night" can be "Parent-" and "teacher night".
func (r *renderer) calWrap(f font.Face, s string, w int) []string {
	var words []string
	for _, word := range strings.Fields(s) {
		for {
			i := strings.Index(word, "-")
			if i <= 0 || i == len(word)-1 {
				break
			}
			words = append(words, word[:i+1])
			word = word[i+1:]
		}
		words = append(words, word)
	}
	var lines []string
	line := ""
	for _, word := range words {
		if parts := r.characterLines(f, word, w); len(parts) > 0 {
			if line != "" {
				lines = append(lines, line)
			}
			lines = append(lines, parts[:len(parts)-1]...)
			line = parts[len(parts)-1]
			continue
		}
		try := word
		if line != "" && !strings.HasSuffix(line, "-") {
			try = line + " " + word
		} else if line != "" {
			try = line + word
		}
		if line != "" && r.width(f, try) > w {
			lines = append(lines, line)
			line = word
			continue
		}
		line = try
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// dayWeather draws a day's forecast with its right edge at right, its words' baseline at base: the
// icon, size tall, then the words. It says where its left edge is, or right when there is none.
func (r *renderer) dayWeather(days []hass.Day, day time.Time, right, base int, f font.Face, size int, words bool) int {
	d, ok := dayForecast(days, day)
	if !ok {
		return right
	}
	text := highLow(d)
	if words {
		if c := conditionWords(d.Condition); c != "" {
			text += "  " + c
		}
	}
	x := right - r.width(f, text)
	r.text(f, text, x, base, dim)
	name, c := weatherGlyph(d.Condition)
	cx := x - r.s(size)/2 - r.s(6)
	r.mdiAt(name, cx, base-capHeight(f)/2, size, c)
	return cx - r.s(size)/2
}
