//go:build !dot && !spot

package display

import (
	"image"
	"strings"
	"testing"
)

// Every symbol on the keyboard is a key that can be tapped, on both Shows' screens: a URL needs ':'
// and '/', and a symbol drawn but not tappable cannot be typed at all.
func TestKeyboardSymbolsCanAllBeTapped(t *testing.T) {
	if !strings.Contains(strings.Join(keyRowsSymbols, ""), ":") {
		t.Fatal("no ':' among the symbols: a URL cannot be typed")
	}
	for _, size := range []image.Point{{1280, 800}, {960, 480}} {
		r := newRenderer(image.NewRGBA(image.Rectangle{Max: size}))
		keyTop, keyH, keyGap, keyW, keyMargin := r.keyTop(), r.keyH(), r.keyGap(), r.keyW(), r.keyMargin()
		pitch := keyW + keyGap
		for row, keys := range keyRowsSymbols {
			x0 := keyMargin + (10-len(keys))*pitch/2
			y := keyTop + row*(keyH+keyGap) + keyH/2
			for i, ch := range keys {
				if got := r.keyAt(x0+i*pitch+keyW/2, y, true); got != string(ch) {
					t.Errorf("%v: the %q key reads as %q", size, ch, got)
				}
			}
		}
	}
}
