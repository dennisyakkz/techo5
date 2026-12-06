//go:build !dot

package display

import (
	"image"
	"image/color"
	"math"
	"math/rand/v2"

	"github.com/HuskerMinion/techo5/echod/internal/config"
)

// The weather art's other land: a Dutch village under a big sky. A far line of trees over flat
// fields, a row of brick houses with pointed, stepped and neck gables, a church with its tower and
// spire, trees between and in front, and a ditch with pollard willows along it. As with the
// mountains, each device's village comes from its own name: how many houses, their gables and
// colors, where the church stands and the trees grow; the weather and the time of day only paint it.
// Windows are lit at dusk, at night and under a dark sky.

// artScene is which land the weather art draws under its sky.
type artScene int

const (
	sceneVillage   artScene = iota // a Dutch village, unless the mountains are chosen
	sceneMountains                 // ranges of mountains and a hill of pines
)

// artSceneNow is the land chosen (config Home.Landscape).
func artSceneNow() artScene {
	if config.Get().Home.Landscape == config.LandscapeMountains {
		return sceneMountains
	}
	return sceneVillage
}

// villageLand is where the flat fields meet the far trees, as a part of the art's height: lower than
// the mountains' horizon, for the big sky over flat land. The sun and the moon rise and set there.
const villageLand = 0.7

// villageInk draws a village's shapes and keeps its skyline, the top of the land in each column,
// which the sun and the moon go behind.
type villageInk struct {
	img     *image.RGBA
	skyline []float64
}

// fill fills the polygon pts in c, and raises the skyline to its top.
func (v *villageInk) fill(pts [][2]float64, c color.RGBA) {
	m := polygonMask(v.img.Rect, pts)
	if m == nil {
		return
	}
	blendMask(v.img, m, m.Rect.Min.X, m.Rect.Min.Y, c, 1)
	for x := m.Rect.Min.X; x < m.Rect.Max.X; x++ {
		for y := m.Rect.Min.Y; y < m.Rect.Max.Y; y++ {
			if a := m.AlphaAt(x, y).A; a > 0 {
				v.skyline[x] = math.Min(v.skyline[x], float64(y)+1-float64(a)/255)
				break
			}
		}
	}
}

// rect fills the rectangle from x0, y0 to x1, y1.
func (v *villageInk) rect(x0, y0, x1, y1 float64, c color.RGBA) {
	v.fill([][2]float64{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}}, c)
}

// oval fills an ellipse centered on x, y.
func (v *villageInk) oval(x, y, rx, ry float64, c color.RGBA) {
	pts := make([][2]float64, 28)
	for i := range pts {
		a := 2 * math.Pi * float64(i) / float64(len(pts))
		pts[i] = [2]float64{x + rx*math.Cos(a), y + ry*math.Sin(a)}
	}
	v.fill(pts, c)
}

// villageHouse is one house of the row, as the village's seed lays it out.
type villageHouse struct {
	x, w, wall float64 // left edge, width, and height of the walls to the eaves
	gable      int     // gablePointed, gableStepped, gableNeck or roofSide
	brick      int     // which of villageBricks
	chimney    float64 // where along the roof a chimney stands, 0 for none
}

// The houses' fronts.
const (
	gablePointed = iota // a plain pointed gable
	gableStepped        // a stepped gable, the old towns' crow steps
	gableNeck           // a neck gable: a tall middle part with curved shoulders
	roofSide            // the long side to the street, a tiled roof over it
)

// villageBricks are the houses' walls by day: red and brown bricks, and the odd white-plastered one.
var villageBricks = []color.RGBA{
	{150, 78, 56, 255}, {124, 62, 48, 255}, {168, 108, 80, 255}, {104, 58, 50, 255}, {140, 90, 70, 255}, {222, 214, 198, 255},
}

// villageDark is how far the time of day takes the village's colors toward the land's shadow.
var villageDark = map[artTime]float64{artDawn: 0.55, artDay: 0.08, artDusk: 0.6, artNight: 0.84}

// villageLit is how many of the windows are lit at each part of the day under a clear sky; a dark sky
// lights more of them.
var villageLit = map[artTime]float64{artDawn: 0.25, artDay: 0, artDusk: 0.4, artNight: 0.5}

// paintVillage draws the village for k into img, under its sky, and returns its skyline.
func paintVillage(img *image.RGBA, k artKey, top, hor color.RGBA) []float64 {
	w, h := float64(k.w), float64(k.h)
	u := math.Min(h, w*0.625)                // the size of things: the panel's height, or a narrow one's width
	lay := rand.New(rand.NewPCG(k.seed, 11)) // the village stays put whatever the weather
	lights := rand.New(rand.NewPCG(k.seed, 13))
	ink := &villageInk{img: img, skyline: make([]float64, k.w)}
	for x := range ink.skyline {
		ink.skyline[x] = h
	}

	overcast, gray := k.overcast(), artGray[k.when]
	snow := k.cond == artSnow
	shadow := map[artTime]color.RGBA{artDawn: {44, 40, 70, 255}, artDay: {46, 84, 70, 255}, artDusk: {40, 28, 52, 255}, artNight: {10, 14, 26, 255}}[k.when]
	if overcast {
		shadow = lerp(shadow, gray, 0.35)
	}
	dark := villageDark[k.when]
	paint := func(c color.RGBA) color.RGBA {
		c = lerp(c, shadow, dark)
		if overcast {
			c = lerp(c, gray, 0.2)
		}
		return c
	}
	snowCol := lerp(color.RGBA{238, 242, 250, 255}, shadow, dark*0.8)
	lit := villageLit[k.when]
	if overcast && k.when == artDay {
		lit = 0.15
	}
	if k.cond == artStorm {
		lit += 0.15
	}

	// The far line of trees on the flat horizon, hazy, and the fields up to it.
	land := h * villageLand
	far := lerp(lerp(hor, top, 0.3), shadow, 0.35)
	ink.rect(0, land-u*0.012, w, h, far)
	for x := -u * 0.02; x < w+u*0.02; x += u * (0.012 + lay.Float64()*0.02) {
		r := u * (0.008 + lay.Float64()*0.016)
		ink.oval(x, land-u*0.012-r*0.4, r*1.3, r, far)
	}
	field := paint(color.RGBA{96, 138, 72, 255})
	if snow {
		field = snowCol
	}
	for i := range 3 {
		y0 := land + float64(i)*(h*0.08)/3
		ink.rect(0, y0, w, h, lerp(lerp(far, field, 0.55+float64(i)*0.18), field, 0))
	}

	// The church: where it stands, and whether its nave runs left or right of the tower.
	base := h * 0.8
	cx := w * (0.22 + lay.Float64()*0.56)
	tw := u * 0.06
	naveLeft := lay.IntN(2) == 0

	// The row of houses along the street, either side of the tower, with a tree in the odd gap.
	var houses []villageHouse
	var treesAt []float64
	for x := -u * 0.04; x < w; {
		hw := u * (0.07 + lay.Float64()*0.05)
		house := villageHouse{x: x, w: hw, wall: u * (0.055 + lay.Float64()*0.05), gable: lay.IntN(4), brick: lay.IntN(len(villageBricks))}
		if lay.IntN(3) == 0 {
			house.chimney = 0.2 + lay.Float64()*0.6
		}
		gap := u * lay.Float64() * 0.012
		if lay.IntN(4) == 0 {
			treesAt = append(treesAt, x+hw+u*0.035)
			gap += u * 0.07
		}
		if x+hw > cx-tw*1.3 && x < cx+tw*1.3 {
			x = cx + tw*1.3 // the tower stands free of the houses
			continue
		}
		houses = append(houses, house)
		x += hw + gap
	}

	// The church behind the row: its nave first, then the tower in front of it.
	roofTile := paint(color.RGBA{78, 54, 50, 255})
	slate := paint(color.RGBA{62, 68, 78, 255})
	if snow {
		roofTile, slate = snowCol, snowCol
	}
	stone := paint(color.RGBA{132, 82, 62, 255})
	nb := base - u*0.012
	naveW, naveWall := u*0.2, u*0.085
	nx := cx + tw*0.3
	if naveLeft {
		nx = cx - tw*0.3 - naveW
	}
	ink.rect(nx, nb-naveWall, nx+naveW, nb, stone)
	ink.fill([][2]float64{{nx - u*0.006, nb - naveWall}, {nx + naveW + u*0.006, nb - naveWall}, {nx + naveW - u*0.03, nb - naveWall - u*0.075}, {nx + u*0.03, nb - naveWall - u*0.075}}, slate)
	for i := range 4 {
		wx := nx + naveW*(0.14+float64(i)*0.22)
		glass := windowColor(lights, lit*0.6, stone)
		ink.rect(wx-u*0.008, nb-naveWall*0.75, wx+u*0.008, nb-naveWall*0.2, glass)
		ink.oval(wx, nb-naveWall*0.75, u*0.008, u*0.008, glass)
	}
	towerH := u * 0.24
	tx0, tx1, ttop := cx-tw/2, cx+tw/2, base-towerH
	ink.rect(tx0, ttop, tx1, base, stone)
	ink.rect(tx0-u*0.004, ttop-u*0.006, tx1+u*0.004, ttop, paint(color.RGBA{110, 68, 54, 255}))
	lantern := tw * 0.72
	lt := ttop - u*0.035
	ink.rect(cx-lantern/2, lt, cx+lantern/2, ttop, stone)
	ink.fill([][2]float64{{cx - lantern/2 - u*0.004, lt}, {cx + lantern/2 + u*0.004, lt}, {cx, lt - u*0.15}}, slate)
	// The weathercock on its rod, and the clock face.
	rod := paint(color.RGBA{60, 50, 40, 255})
	ink.rect(cx-u*0.0015, lt-u*0.175, cx+u*0.0015, lt-u*0.145, rod)
	ink.fill([][2]float64{{cx - u*0.008, lt - u*0.168}, {cx + u*0.01, lt - u*0.17}, {cx + u*0.004, lt - u*0.18}}, rod)
	face := paint(color.RGBA{236, 226, 196, 255})
	ink.oval(cx, ttop+u*0.035, tw*0.28, tw*0.28, face)
	ink.rect(cx-u*0.001, ttop+u*0.02, cx+u*0.001, ttop+u*0.036, rod)
	ink.rect(cx, ttop+u*0.034, cx+u*0.011, ttop+u*0.036, rod)
	for i := range 2 { // the louvres of the bell chamber, and the door
		y := ttop + u*(0.08+float64(i)*0.05)
		ink.rect(cx-tw*0.14, y, cx+tw*0.14, y+u*0.03, windowColor(lights, 0, stone))
	}
	ink.rect(cx-tw*0.2, base-u*0.045, cx+tw*0.2, base, paint(color.RGBA{70, 44, 34, 255}))

	// The houses.
	for _, hs := range houses {
		drawHouse(ink, hs, base, u, paint(villageBricks[hs.brick]), roofTile, snow, snowCol, lights, lit)
	}

	// Trees in the gaps and over the roofs, round ones and slender poplars.
	leaf := paint(color.RGBA{58, 98, 52, 255})
	if snow {
		leaf = lerp(leaf, snowCol, 0.35)
	}
	trunk := paint(color.RGBA{70, 52, 40, 255})
	for range 2 + lay.IntN(3) {
		treesAt = append(treesAt, lay.Float64()*w)
	}
	for _, x := range treesAt {
		if math.Abs(x-cx) < tw*1.6 {
			continue
		}
		y := base + u*0.004
		if lay.IntN(3) == 0 {
			th := u * (0.14 + lay.Float64()*0.06)
			ink.rect(x-u*0.003, y-th*0.2, x+u*0.003, y, trunk)
			ink.oval(x, y-th*0.58, u*0.017, th*0.42, lerp(leaf, shadow, 0.15))
			continue
		}
		r := u * (0.035 + lay.Float64()*0.02)
		ink.rect(x-u*0.005, y-r*1.4, x+u*0.005, y, trunk)
		for range 4 {
			ink.oval(x+(lay.Float64()-0.5)*r*1.1, y-r*1.7-(lay.Float64()-0.3)*r*0.8, r*(0.55+lay.Float64()*0.3), r*(0.5+lay.Float64()*0.25), leaf)
		}
	}

	// The grass in front, a ditch across it with the sky in the water, and pollard willows along it.
	grass := paint(color.RGBA{70, 112, 56, 255})
	if snow {
		grass = snowCol
	}
	dy := base + (h-base)*0.45
	ink.rect(0, base, w, dy, grass)
	ink.rect(0, dy, w, h, lerp(grass, shadow, 0.18))
	water := lerp(k.skyAt(h*0.25), shadow, 0.25)
	if snow {
		water = lerp(water, snowCol, 0.5)
	}
	ink.fill([][2]float64{{0, dy}, {w, dy - u*0.006}, {w, dy + u*0.014}, {0, dy + u*0.018}}, water)
	willow := paint(color.RGBA{86, 112, 72, 255})
	if snow {
		willow = lerp(willow, snowCol, 0.3)
	}
	for range 3 + lay.IntN(4) {
		drawWillow(ink, lay, lay.Float64()*w, dy+u*0.004, u, trunk, willow, !snow)
	}
	return ink.skyline
}

// drawHouse draws a house of the row standing on base: its walls and gable, roof, chimney and windows.
func drawHouse(ink *villageInk, hs villageHouse, base, u float64, wall, roof color.RGBA, snow bool, snowCol color.RGBA, lights *rand.Rand, lit float64) {
	x0, x1, eave := hs.x, hs.x+hs.w, base-hs.wall
	w := hs.w
	var top float64 // the top of the front, for the chimney
	switch hs.gable {
	case gablePointed:
		top = eave - w*0.55
		ink.fill([][2]float64{{x0, base}, {x0, eave}, {x0 + w/2, top}, {x1, eave}, {x1, base}}, wall)
		if snow {
			ink.fill([][2]float64{{x0 - u*0.004, eave + u*0.004}, {x0 + w/2, top - u*0.006}, {x1 + u*0.004, eave + u*0.004}, {x0 + w/2, top + u*0.008}}, snowCol)
		}
	case gableStepped:
		const steps = 3
		sw, sh := w/(2*steps+1), w*0.15
		pts := [][2]float64{{x0, base}, {x0, eave}}
		for j := range steps {
			y := eave - float64(j+1)*sh
			pts = append(pts, [2]float64{x0 + float64(j)*sw, y}, [2]float64{x0 + float64(j+1)*sw, y})
		}
		top = eave - float64(steps+1)*sh
		pts = append(pts, [2]float64{x0 + steps*sw, top}, [2]float64{x1 - steps*sw, top})
		for j := steps - 1; j >= 0; j-- {
			y := eave - float64(j+1)*sh
			pts = append(pts, [2]float64{x1 - float64(j+1)*sw, y}, [2]float64{x1 - float64(j)*sw, y})
		}
		pts = append(pts, [2]float64{x1, eave}, [2]float64{x1, base})
		ink.fill(pts, wall)
	case gableNeck:
		nx0, nx1 := x0+w*0.28, x1-w*0.28
		shoulder, neck := eave-w*0.32, eave-w*0.72
		top = neck - w*0.12
		pts := [][2]float64{{x0, base}, {x0, eave}}
		pts = append(pts, curve([2]float64{x0, eave}, [2]float64{nx0, eave}, [2]float64{nx0, shoulder})...)
		pts = append(pts, [2]float64{nx0, neck}, [2]float64{x0 + w/2, top}, [2]float64{nx1, neck}, [2]float64{nx1, shoulder})
		pts = append(pts, curve([2]float64{nx1, shoulder}, [2]float64{nx1, eave}, [2]float64{x1, eave})...)
		pts = append(pts, [2]float64{x1, base})
		ink.fill(pts, wall)
	default: // roofSide
		top = eave - w*0.42
		ink.rect(x0, eave, x1, base, wall)
		ink.fill([][2]float64{{x0 - u*0.006, eave}, {x1 + u*0.006, eave}, {x1 - w*0.18, top}, {x0 + w*0.18, top}}, roof)
	}
	if hs.chimney > 0 {
		cx := x0 + w*hs.chimney
		if hs.gable != roofSide {
			cx = x0 + w*0.5 + (hs.chimney-0.5)*w*0.3
		}
		ink.rect(cx-u*0.006, top-u*0.012, cx+u*0.006, top+u*0.02, lerp(wall, roof, 0.5))
	}

	// The windows: a row or two under the eaves, one in the gable, and the door.
	rows := 1
	if hs.wall > u*0.075 {
		rows = 2
	}
	cols := max(1, int(w/(u*0.032)))
	cell := w / float64(cols)
	ww, wh := cell*0.42, hs.wall*0.2
	for r := range rows {
		y := eave + hs.wall*(0.18+float64(r)*0.42)
		for c := range cols {
			if r == rows-1 && c == 0 {
				ink.rect(x0+cell*0.3, base-hs.wall*0.42, x0+cell*0.3+ww, base, lerp(wall, color.RGBA{30, 24, 20, 255}, 0.6))
				lights.Float64()
				continue
			}
			wx := x0 + cell*(float64(c)+0.5) - ww/2
			ink.rect(wx, y, wx+ww, y+wh, windowColor(lights, lit, wall))
		}
	}
	if hs.gable != roofSide {
		gx, gy := x0+w/2, eave-w*0.2
		ink.rect(gx-ww*0.4, gy-wh*0.5, gx+ww*0.4, gy+wh*0.5, windowColor(lights, lit*0.7, wall))
	}
}

// windowColor is a window in a wall of color wall: lit, one time in as many as lit says, or dark glass.
// It draws from lights every time, so which windows are lit stays the same from one picture to the next.
func windowColor(lights *rand.Rand, lit float64, wall color.RGBA) color.RGBA {
	if lights.Float64() < lit {
		return color.RGBA{255, 206, 120, 255}
	}
	return lerp(wall, color.RGBA{24, 30, 42, 255}, 0.62)
}

// curve is a quadratic curve from a toward c, bent by b, as a few points after a.
func curve(a, b, c [2]float64) [][2]float64 {
	pts := make([][2]float64, 0, 6)
	for i := 1; i <= 6; i++ {
		t := float64(i) / 6
		pts = append(pts, [2]float64{
			(1-t)*(1-t)*a[0] + 2*(1-t)*t*b[0] + t*t*c[0],
			(1-t)*(1-t)*a[1] + 2*(1-t)*t*b[1] + t*t*c[1],
		})
	}
	return pts
}

// drawWillow draws a pollard willow standing at x, y: a short thick trunk with a knot on top, and
// thin shoots fanning up from it, leafy at their tips unless it is winter's.
func drawWillow(ink *villageInk, lay *rand.Rand, x, y, u float64, trunk, leaf color.RGBA, leaves bool) {
	th := u * (0.045 + lay.Float64()*0.02)
	ink.fill([][2]float64{{x - u*0.01, y}, {x + u*0.01, y}, {x + u*0.007, y - th}, {x - u*0.007, y - th}}, trunk)
	ink.oval(x, y-th, u*0.012, u*0.008, trunk)
	n := 9 + lay.IntN(4)
	for i := range n {
		a := -math.Pi/2 + (float64(i)/float64(n-1)-0.5)*1.9 + (lay.Float64()-0.5)*0.15
		l := u * (0.04 + lay.Float64()*0.03)
		tx, ty := x+math.Cos(a)*l, y-th+math.Sin(a)*l
		nx, ny := -math.Sin(a)*u*0.0016, math.Cos(a)*u*0.0016
		ink.fill([][2]float64{{x + nx*1.5, y - th + ny*1.5}, {tx, ty}, {x - nx*1.5, y - th - ny*1.5}}, trunk)
		if leaves {
			ink.oval(tx-math.Cos(a)*l*0.25, ty-math.Sin(a)*l*0.25, u*0.011, u*0.016, leaf)
		}
	}
}
