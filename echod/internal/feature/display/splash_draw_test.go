//go:build !dot && !spot

package display

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The splash at every panel size, early and once it says what it is waiting for: the mark decodes,
// the rings stay on the canvas, and with SHOW_PREVIEW set each is written there to look at.
func TestSplashDrawsAtEverySize(t *testing.T) {
	previewFont(t)
	dir := os.Getenv("SHOW_PREVIEW")
	for _, panel := range []struct {
		name       string
		wide, high int
	}{
		{"", showWide, showHigh},
		{"-show8", show8Wide, show8High},
	} {
		s := newSplash(panel.wide, panel.high)
		if s == nil {
			t.Fatal("the mark did not decode")
		}
		for _, c := range []struct {
			name    string
			elapsed time.Duration
		}{
			{"", 1100 * time.Millisecond},
			{"-waiting", waitingAfter + 2*time.Second},
		} {
			r := newRenderer(image.NewRGBA(image.Rect(0, 0, panel.wide, panel.high)))
			r.drawSplash(s, c.elapsed)
			if dir == "" {
				continue
			}
			f, err := os.Create(filepath.Join(dir, "splash"+panel.name+c.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(f, r.dst); err != nil {
				t.Fatal(err)
			}
			f.Close()
		}
	}
}
