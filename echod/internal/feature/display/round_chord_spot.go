//go:build spot

package display

import (
	"image/color"
	"math"
)

// chordAt is how wide the round screen is at baseline y, less a margin either side.
func chordAt(y int) int {
	d := float64(y - center)
	return int(2*math.Sqrt(math.Max(float64(center*center)-d*d, 0))) - 80
}

// calendarReads is how well a calendar's color c reads on the Spot, as readableCalendarColor holds a
// color picked for it to: the dot beside an event, on the ground.
func calendarReads(c color.RGBA) []float64 { return []float64{colorContrast(c, colIconGround)} }
