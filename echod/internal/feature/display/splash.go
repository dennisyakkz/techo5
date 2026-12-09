//go:build !dot && !spot

package display

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log/slog"
	"math"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/dashboard"
	"github.com/HuskerMinion/techo5/echod/internal/feature/hastate"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
)

// The Buddyplan mark, drawn while the device comes up, with rings pulsing outward from it until
// Home Assistant is listening. Its source is logo/buddyplan.svg, rendered to the file's size with
// -background none, so it sits on the ground without a rectangle.
//
//go:embed assets/buddyplan.png
var logoPNG []byte

const (
	// logoScale is how much larger than the file the mark is drawn on a Show 5's panel (drawnFor
	// wide); the file is 317×276, which leaves room below it for the waiting text there.
	logoScale = 1.0

	// arcCenter is where the rings radiate from, in the file's own pixels: the middle of the mark.
	arcCenterX, arcCenterY = 158, 138

	// The pulse: rings leave the mark at arcFrom pixels from the center and fade out by arcTo,
	// arcCount of them in flight, one full sweep every arcPeriod.
	arcFrom   = 215.0
	arcTo     = 560.0
	arcCount  = 3
	arcPeriod = 3000 * time.Millisecond
	arcWidth  = 4.0
	// arcFeather is how far from the waiting text the rings fade out.
	arcFeather = 28.0
	// arcSpread is how far above and below the horizontal the arcs reach, in radians; from a
	// right angle on they are whole rings.
	arcSpread = math.Pi / 2

	// waitingAfter is when the splash starts saying what it is waiting for: long enough that a
	// device which is already adopted is up and gone before it shows, short enough that nobody
	// sits watching a screen that looks stuck.
	waitingAfter = 12 * time.Second

	// splashMin is the least the splash is shown, so a fast connection still shows the mark.
	splashMin = 4 * time.Second

	// noAddressWait is how long after the start a device with no network address waits before the Wi-Fi
	// page opens by itself, ending the splash: long enough for a lease on a slow network, short enough
	// that a fresh unit, or one in a house it has no network for, is not left on the splash.
	noAddressWait = 45 * time.Second

	// noHomeAssistantWait is how long a device with no Home Assistant access waits on the splash for
	// Home Assistant to add it before showing the clock: a device already in a Home Assistant is
	// usually listening well inside it.
	noHomeAssistantWait = 60 * time.Second

	// unreachableWait is how long a device with Home Assistant access waits on the splash for a Home
	// Assistant that does not come (#695): one that moved to a new address, or is down. Well past a
	// Home Assistant restarting, which a device already in it rides out; then the clock, the alarms
	// and the settings, the way to the setup page among them, which the splash had kept from reach.
	unreachableWait = 3 * time.Minute
)

// splashGivesWay is whether the splash ends now, elapsed since the start, and why, for the log: Home
// Assistant listening, or the Dashboard being the app's (both after splashMin), or, while it is not, something ringing, the Wi-Fi page, a
// browser asking to be let into the setup page, Home Assistant having refused the device's access, no
// Home Assistant access after noHomeAssistantWait, or access to one that has not come after
// unreachableWait.
//
// The setup page and a refused token are the way out of a splash that will not end on its own (#706):
// the setup page is where new access is given, and a browser asking to be let in waits for a tap on
// Allow, which the splash covered; and a Home Assistant that refuses the token it has will not come
// however long the splash waits for it.
//
// The app's screen does not need Home Assistant: a device adopted through ESPHome waits for Home
// Assistant to connect to it and has no address of its own to try, so on a network without that Home
// Assistant it could not tell it apart from one never adopted, and stood a minute saying to go and
// adopt it.
func splashGivesWay(elapsed time.Duration, here, app, ringing, wifi, access, refused, asking bool) (bool, string) {
	switch {
	case here && elapsed >= splashMin:
		return true, "done"
	case app && elapsed >= splashMin:
		return true, "the Dashboard is the app's"
	case ringing:
		return true, "something is ringing"
	case wifi:
		return true, "Wi-Fi setup"
	case asking:
		return true, "a browser is asking to be let in"
	case refused:
		return true, "Home Assistant refused this device's access"
	case !access && elapsed >= noHomeAssistantWait:
		return true, "no Home Assistant access"
	case access && elapsed >= unreachableWait:
		return true, "Home Assistant has not come"
	}
	return false, ""
}

// splashForApp is whether the Dashboard is the app's (splashGivesWay). A variable, for the tests.
var splashForApp = func() bool { return dashboard.Get().Mode() == config.DashboardApp }

// splashInProportion is whether the mark is drawn in proportion to the panel (splashScale): on every
// board, since no bootloader paints this mark for the splash to match. A variable, which a board of
// this build can set.
var splashInProportion = func() bool { return true }

var (
	// navy is the splash's ground: a deep ink with the mark's teal in it.
	navy = color.RGBA{0x14, 0x22, 0x25, 255}
	// teal is the mark's own light teal, for the waiting text; coral, its warm color, for the rings.
	teal  = color.RGBA{0x80, 0xab, 0xaa, 255}
	coral = color.RGBA{0xe6, 0x7d, 0x64, 255}
)

// splashScale is how large the mark is drawn on a panel w wide: in proportion to the panel, logoScale
// on a Show 5's and a third larger on a Show 8's, on a board that says so (splashInProportion), and at
// logoScale on one that does not.
func splashScale(w int) float64 {
	if splashInProportion() {
		return logoScale * float64(w) / drawnFor
	}
	return logoScale
}

// splash is the mark, scaled once, and where its arcs are centered on the canvas.
type splash struct {
	img    *image.RGBA
	at     image.Point // top-left on the canvas
	cx, cy float64     // arc center on the canvas
	k      float64     // how much larger than on a Show the mark is drawn: the arcs grow with it
}

func newSplash(w, h int) *splash {
	src, err := png.Decode(bytes.NewReader(logoPNG))
	if err != nil {
		slog.Error("decoding the logo failed", "err", err)
		return nil
	}
	scale := splashScale(w)
	sw := int(float64(src.Bounds().Dx()) * scale)
	sh := int(float64(src.Bounds().Dy()) * scale)
	img := image.NewRGBA(image.Rect(0, 0, sw, sh))
	xdraw.CatmullRom.Scale(img, img.Bounds(), src, src.Bounds(), draw.Src, nil)
	at := image.Pt((w-sw)/2, (h-sh)/2)
	return &splash{
		img: img, at: at,
		cx: float64(at.X) + arcCenterX*scale,
		cy: float64(at.Y) + arcCenterY*scale,
		k:  scale / logoScale,
	}
}

// draw paints the splash for the moment t into the elapsed animation.
func (r *renderer) drawSplash(s *splash, elapsed time.Duration) {
	fillCanvas(r.dst, navy)
	if s == nil {
		r.text(r.title, "Buddyplan", (r.w-r.width(r.title, "Buddyplan"))/2, r.h/2, coral)
		return
	}
	waiting := elapsed >= waitingAfter
	var clear image.Rectangle
	if waiting {
		clear = r.splashWaitingBox(s).Inset(-r.s(18))
	}
	r.arcs(s, elapsed, clear)
	draw.Draw(r.dst, s.img.Bounds().Add(s.at), s.img, image.Point{}, draw.Over)
	if waiting {
		r.splashWaiting(s)
	}
}

// splashWaiting says what the splash is waiting for, once it has been up long enough that waiting is
// the explanation.
//
// The mark stays until Home Assistant subscribes, which does not happen until somebody accepts the
// device there. Between flashing a unit and adopting it that can be minutes, or as long as it takes
// to walk to a computer, and the screen said nothing at all - so it reads as a device that has hung
// on its first boot. Somebody sat in front of one for ten minutes before finding out that accepting
// the ESPHome prompt was what freed it (techo5-checkers issue #2). It costs two lines to say so.
//
// Not said from the first frame: a device that is adopted already reaches Home Assistant in a couple
// of seconds, and telling that owner to go and do something they did not need to do would be worse
// than saying nothing.
func (r *renderer) splashWaiting(s *splash) {
	what, where, y, lead := r.splashWaitingLines(s)
	r.text(r.tiny, what, (r.w-r.width(r.tiny, what))/2, y, teal)
	r.text(r.tiny, where, (r.w-r.width(r.tiny, where))/2, y+lead, dim)
}

// splashWaitingBox is where the two waiting lines are drawn, which the rings keep clear of.
func (r *renderer) splashWaitingBox(s *splash) image.Rectangle {
	what, where, y, lead := r.splashWaitingLines(s)
	m := r.tiny.Metrics()
	wide := max(r.width(r.tiny, what), r.width(r.tiny, where))
	return image.Rect((r.w-wide)/2, y-m.Ascent.Ceil(), (r.w+wide)/2, y+lead+m.Descent.Ceil())
}

// splashWaitingLines is the two waiting lines and the baseline of the first, with the step to the
// second.
func (r *renderer) splashWaitingLines(s *splash) (what, where string, y, lead int) {
	// The path is Home Assistant's own menu, which follows Home Assistant's language, not the screen's.
	where = "Settings > Devices & services > ESPHome"
	what = tr("ui_waiting_for_home_assistant")
	// Below the mark, which reaches within about seventy pixels of the bottom on this panel: the two
	// lines go in what is left rather than over the wordmark. If a panel ever leaves less room than
	// they need, they sit on the bottom edge instead of climbing onto the mark.
	gap := r.s(26)
	lead = r.s(32)
	y = s.at.Y + s.img.Bounds().Dy() + gap
	if bottom := r.h - r.s(6); y+lead > bottom {
		y = bottom - lead
	}
	return what, where, y, lead
}

// arcs draws arcCount rings expanding from the mark, each fading as it travels: whole rings, or
// with an arcSpread under a right angle only the arcs to both sides. They stay out of clear, fading
// out over arcFeather before its edge, so text there is not crossed.
// Only the band the arcs can reach is scanned, and only pixels near a ring are touched.
func (r *renderer) arcs(s *splash, elapsed time.Duration, clear image.Rectangle) {
	phase := math.Mod(elapsed.Seconds()/arcPeriod.Seconds(), 1)
	var radii [arcCount]float64
	var fades [arcCount]float64
	for i := range arcCount {
		p := math.Mod(phase+float64(i)/arcCount, 1)
		radii[i] = (arcFrom + p*(arcTo-arcFrom)) * s.k
		fades[i] = (1 - p) * (1 - p) // brighter near the mark, gone at the edge
	}
	to, width := arcTo*s.k, arcWidth*s.k
	x0 := max(int(s.cx-to-width), 0)
	x1 := min(int(s.cx+to+width), r.w-1)
	y0 := max(int(s.cy-to*math.Sin(arcSpread)-width), 0)
	y1 := min(int(s.cy+to*math.Sin(arcSpread)+width), r.h-1)
	whole := arcSpread >= math.Pi/2
	pix := r.dst.Pix
	for y := y0; y <= y1; y++ {
		dy := float64(y) - s.cy
		for x := x0; x <= x1; x++ {
			dx := float64(x) - s.cx
			if !whole && math.Abs(dy) > math.Abs(dx)*math.Tan(arcSpread) {
				continue // outside the two sideways cones
			}
			d := math.Hypot(dx, dy)
			for i := range arcCount {
				w := math.Abs(d - radii[i])
				if w > width {
					continue
				}
				a := (1 - w/width) * fades[i]
				if !clear.Empty() {
					a *= clearFade(x, y, clear, arcFeather*s.k)
				}
				if !whole { // soften the cone edges
					edge := 1 - math.Abs(dy)/(math.Abs(dx)*math.Tan(arcSpread)+1e-9)
					a *= math.Min(edge*4, 1)
				}
				o := r.dst.PixOffset(x, y)
				pix[o] = blend(pix[o], coral.R, a)
				pix[o+1] = blend(pix[o+1], coral.G, a)
				pix[o+2] = blend(pix[o+2], coral.B, a)
			}
		}
	}
}

// clearFade is how much of a ring is drawn at x, y near a rectangle it keeps clear of: none inside,
// rising to all of it feather pixels away.
func clearFade(x, y int, clear image.Rectangle, feather float64) float64 {
	dx := max(clear.Min.X-x, x-(clear.Max.X-1), 0)
	dy := max(clear.Min.Y-y, y-(clear.Max.Y-1), 0)
	if dx == 0 && dy == 0 {
		return 0
	}
	return math.Min(math.Hypot(float64(dx), float64(dy))/feather, 1)
}

func blend(under, over uint8, a float64) uint8 {
	return uint8(float64(under)*(1-a) + float64(over)*a + 0.5)
}

// homeAssistantHere is what ends the splash: Home Assistant's voice pipeline listening, or, on a
// screen without microphones that has no voice assistant for it to listen to, Home Assistant
// connected and following its entities. Waiting for the pipeline there kept the logo up for good.
func homeAssistantHere() bool {
	if !hasMicrophone() {
		return hastate.Get().Subscribed()
	}
	return voice.Get().Ready()
}
