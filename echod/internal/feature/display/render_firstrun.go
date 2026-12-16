//go:build !dot && !spot

package display

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"golang.org/x/image/font"

	"github.com/HuskerMinion/techo5/echod/internal/feature/firstrun"
)

// firstRun draws first run's step (firstrun.go): the welcome card at either end, and between them a
// card with a title, a few lines and the step's buttons along its foot. The name step lays the rooms
// out over the lines' foot, and the Home Assistant step's key view puts the key's QR code at the right.
func (r *renderer) firstRun(s scene, v firstRunView) {
	switch v.step {
	case frHello:
		r.welcomeCard(tr("firstrun_tap_to_begin"))
		return
	case frDone:
		r.welcomeCard(tr("firstrun_tap_to_finish"))
		return
	}
	r.useFont()
	if v.typing != "" {
		fillCanvas(r.dst, walnut)
		title, goLabel := tr("firstrun_name_this_device"), tr("firstrun_save")
		if v.typing == "room" {
			title = tr("firstrun_the_room_it_is_in")
		}
		shown, message := v.text, false
		if v.typeErr != "" {
			shown, message = v.typeErr, true
		}
		r.keyboard(title, shown, message, v.shifted, v.symbols, goLabel)
		return
	}
	r.frGround()
	left := r.margin + r.s(40)
	room := r.w - 2*r.margin - r.s(80)
	keyView := frKeyView(v)
	var code image.Rectangle
	if keyView {
		// The QR code holds the key and nothing else: a phone reads it and pastes it into Home
		// Assistant's box. The typed key stays beside it.
		side := r.s(200)
		code = image.Rect(r.w-r.margin-r.s(40)-side, r.s(140), r.w-r.margin-r.s(40), r.s(140)+side)
		room = code.Min.X - left - r.s(24)
	}
	title, lines, note := firstRunText(v, s.now)
	if frShowsBack(v) {
		b := r.frBackRect()
		r.bevel(b, shift(walnut, 30), true)
		r.text(r.title, frBackMark, b.Min.X+(b.Dx()-r.width(r.title, frBackMark))/2, r.s(118), cream)
	}
	r.text(r.title, title, left+r.frTitleIndent(v), r.s(118), amber)
	count := fmt.Sprintf(tr("firstrun_step_d_of_d"), v.number, v.of)
	r.text(r.small, count, r.w-r.margin-r.s(40)-r.width(r.small, count), r.s(110), dim)
	buttons := firstRunButtons(v)
	placed, y := r.frText(lines, note, room, r.frFloor(v, buttons))
	for _, l := range placed {
		r.text(l.face, l.text, left, l.y, l.col)
	}
	if keyView {
		// Large, in as many pieces as it takes to fit: it is read off the screen and typed.
		y += r.s(6)
		face, step, parts := r.frKeyLines(v.key, room)
		for _, part := range parts {
			r.text(face, part, left, y, amber)
			y += step
		}
		r.qrCode(v.key, code)
	}
	if frLangFieldsShown(v) {
		r.frLangFields(v, s.now)
	}
	if v.step == frLanguage && !v.standalone {
		r.keyRow(r.frLangRects(), frLangLabels(), func(i int) bool { return frLangs[i].Code == v.lang })
	}
	if frFieldsShown(v) {
		r.frFields(v)
	}
	if frRoomsShown(v) {
		r.keyRow(r.frRoomRects(), frRoomLabels(), func(i int) bool {
			return frRooms[i] == v.room || (frRooms[i] == "Other" && v.room != "" && !isListedRoom(v.room))
		})
	}
	for i, b := range r.frButtonRects(buttons) {
		last := i == len(buttons)-1
		label := buttons[i].label
		if flat() {
			style := btnSecondary
			if last {
				style = btnPrimary
			}
			ink := r.flatButton(b, float64(r.s(brandRadBase)), style)
			r.text(r.body, label, b.Min.X+(b.Dx()-r.width(r.body, label))/2, b.Min.Y+b.Dy()/2+r.s(12), ink)
			continue
		}
		fill, ink := shift(walnut, 30), cream
		if last {
			fill, ink = amber, walnut
		}
		r.bevel(b, fill, true)
		r.text(r.body, label, b.Min.X+(b.Dx()-r.width(r.body, label))/2, b.Min.Y+b.Dy()/2+r.s(12), ink)
	}
}

// placedLine is a line of words with where and how it is drawn.
type placedLine struct {
	face font.Face
	text string
	y    int // its baseline
	col  color.RGBA
}

// frText lays a step's lines and its note out under the title, from s(170): in the usual size, or
// smaller when that would run into what is under them (floor, the top of the buttons or the rooms), as
// a longer language's words can. It returns the lines and the baseline after the last. wrapLines, not
// wrap: a Japanese paragraph has no spaces to break on.
func (r *renderer) frText(lines []string, note string, room, floor int) ([]placedLine, int) {
	lay := func(face font.Face, pitch int) ([]placedLine, int) {
		var out []placedLine
		y := r.s(170)
		for _, para := range lines {
			for _, line := range r.wrapLines(face, para, room) {
				out = append(out, placedLine{face, line, y, cream})
				y += pitch
			}
		}
		if note != "" {
			for _, line := range r.wrapLines(r.tiny, note, room) {
				out = append(out, placedLine{r.tiny, line, y, dim})
				y += r.s(32)
			}
		}
		return out, y
	}
	out, y := lay(r.small, r.s(40))
	if len(out) > 0 && out[len(out)-1].y+r.s(10) > floor {
		out, y = lay(r.tiny, r.s(32))
	}
	return out, y
}

// frKeyLines are the key in the key view: large, in as many pieces as it takes to fit room, or in the
// lines' size when the large one takes more than two; with the face and the step between them.
func (r *renderer) frKeyLines(key string, room int) (font.Face, int, []string) {
	face, step := r.body, r.s(44)
	parts := splitToFit(key, func(p string) bool { return r.width(face, p) <= room })
	if len(parts) > 2 {
		face, step = r.small, r.s(40)
		parts = splitToFit(key, func(p string) bool { return r.width(face, p) <= room })
	}
	return face, step, parts
}

// frFloor is the top of what is under a step's lines: the languages or the rooms on their steps, else
// the buttons, else the card's foot.
func (r *renderer) frFloor(v firstRunView, buttons []frButton) int {
	switch {
	case v.step == frLanguage && !v.standalone:
		return r.frLangRects()[0].Min.Y
	case frRoomsShown(v):
		return r.frRoomRects()[0].Min.Y
	case len(buttons) > 0:
		return r.h - r.s(64) - r.s(72)
	}
	return r.h - r.s(40)
}

// frRoomLabels are the rooms' buttons. The rooms are saved as they are, and Home Assistant shows them
// as its areas, so they keep their words; Other is a button, not a room, and is in the screen's.
func frRoomLabels() []string {
	labels := append([]string(nil), frRooms...)
	labels[len(labels)-1] = tr("firstrun_other_room")
	return labels
}

// isListedRoom is whether room is one of the rooms offered, rather than one typed under Other.
func isListedRoom(room string) bool {
	for _, k := range frRooms[:len(frRooms)-1] {
		if k == room {
			return true
		}
	}
	return false
}

// frKeyPer is how many keys go in a row: two rows while they fit, three from fourteen on, when
// seven names to a row are wider than the row is.
func frKeyPer(n int) int {
	if n > 13 {
		return (n + 2) / 3
	}
	return (n + 1) / 2
}

// frRoomRects are where the name step's rooms go: two rows of four, over the buttons.
func (r *renderer) frRoomRects() []image.Rectangle { return r.frKeyRects(len(frRooms)) }

// frLangRects are where the language step's languages go: two rows over the buttons, six and five,
// where the rooms' two rows go, or three rows once there are too many languages for two. Each key
// is as wide as its name needs, with what the row has left shared out among them: a few names are
// longer than an even share of the row.
func (r *renderer) frLangRects() []image.Rectangle {
	r.useFont()
	labels := frLangLabels()
	keys := r.frKeyRects(len(labels))
	left := r.margin + r.s(40)
	room := r.w - 2*r.margin - r.s(80)
	gap := r.s(14)
	per := frKeyPer(len(labels))
	out := make([]image.Rectangle, len(labels))
	for start := 0; start < len(labels); start += per {
		row := labels[start:min(len(labels), start+per)]
		need := 0
		for _, l := range row {
			need += r.width(r.tiny, l)
		}
		extra := (room - (len(row)-1)*gap - need) / len(row)
		x := left
		for i, l := range row {
			w := r.width(r.tiny, l) + extra
			out[start+i] = image.Rect(x, keys[start+i].Min.Y, x+w, keys[start+i].Max.Y)
			x += w + gap
		}
	}
	return out
}

// frLangLabels are the languages' keys, each in its own words.
func frLangLabels() []string {
	out := make([]string, len(frLangs))
	for i, l := range frLangs {
		out[i] = frLangLabel(l)
	}
	return out
}

// frKeyRects are where n keys go in rows over the buttons, the first row the fuller.
func (r *renderer) frKeyRects(n int) []image.Rectangle {
	left := r.margin + r.s(40)
	room := r.w - 2*r.margin - r.s(80)
	gap, h := r.s(14), r.s(50)
	per := frKeyPer(n)
	rows := (n + per - 1) / per
	vgap := gap
	if rows > 2 {
		h, vgap = r.s(44), r.s(6) // three rows have to leave the lines above them their room too
	}
	w := (room - (per-1)*gap) / per
	top := r.h - r.s(64) - r.s(72) - r.s(16) - rows*h - (rows-1)*vgap
	out := make([]image.Rectangle, n)
	for i := range n {
		x, y := left+(i%per)*(w+gap), top+(i/per)*(h+vgap)
		out[i] = image.Rect(x, y, x+w, y+h)
	}
	return out
}

// frButtonRects are where a step's buttons go: along the card's foot, from the right, the last one
// rightmost, each as wide as its label needs. Taps are read against the same rectangles.
func (r *renderer) frButtonRects(buttons []frButton) []image.Rectangle {
	r.useFont()
	bottom := r.h - r.s(64)
	top := bottom - r.s(72)
	gap := r.s(24)
	right := r.w - r.margin - r.s(40)
	out := make([]image.Rectangle, len(buttons))
	for i := len(buttons) - 1; i >= 0; i-- {
		w := max(r.s(180), r.width(r.body, buttons[i].label)+r.s(56))
		out[i] = image.Rect(right-w, top, right, bottom)
		right -= w + gap
	}
	return out
}

// frKeyView is whether the Home Assistant step shows the key and its QR code.
func frKeyView(v firstRunView) bool {
	return v.step == frHome && !v.home && v.adopt.IsZero() && v.showKey && v.key != "" && v.wifi.Address != ""
}

// frShowsBack is whether the step shows Back: on the steps that have one (firstrun.HasBack), and not
// while the keyboard is up (it has Cancel), a rename restarts the daemon, or the key is up (as on the
// Spot: the key is read off the screen, and Back would take it away).
func frShowsBack(v firstRunView) bool {
	return firstrun.HasBack(v.step) && v.typing == "" && !v.renaming && !frKeyView(v)
}

// frBackMark is Back's face: a chevron, which needs no words in any language. The buttons' row along
// the foot has no room for one more on the Home Assistant step of a Show 5.
const frBackMark = "‹"

// frBackRect is where Back goes: a square key at the left of the title, the way a page's back arrow
// sits, apart from the step's own buttons along the foot.
func (r *renderer) frBackRect() image.Rectangle {
	left := r.margin + r.s(40)
	return image.Rect(left, r.s(76), left+r.s(60), r.s(136))
}

// frTitleIndent is how far the title moves right for Back beside it.
func (r *renderer) frTitleIndent(v firstRunView) int {
	if !frShowsBack(v) {
		return 0
	}
	return r.s(76)
}

// firstRunText is a step's title, its lines, and a smaller note under them, in the screen's language.
// Names, the network and addresses go into the words as they are.
func firstRunText(v firstRunView, now time.Time) (string, []string, string) {
	switch v.step {
	case frLanguage:
		if v.standalone {
			// No lines: the language, the clock and the time zone are fields (frLangFields).
			return tr("firstrun_title_language_zone"), nil, ""
		}
		// One line: the languages take the rest of the card.
		return tr("firstrun_title_language"), []string{frClockLine(now, v.clock24)}, ""
	case frWifi:
		if !v.wifi.Connected {
			return tr("firstrun_title_wifi"), []string{
				fmt.Sprintf(tr("firstrun_wifi_none"), v.name),
				tr("firstrun_wifi_needed"),
			}, ""
		}
		lines := []string{fmt.Sprintf(tr("firstrun_wifi_connected_to"), v.wifi.SSID)}
		if v.wifi.Address != "" {
			lines = append(lines, fmt.Sprintf(tr("firstrun_wifi_address"), v.wifi.Address))
		}
		return tr("firstrun_title_wifi"), lines, ""
	case frZone:
		at := now.Format("3:04 PM")
		if clock24.Load() {
			at = now.Format("15:04")
		}
		if v.standalone {
			// Set to the Netherlands' at the start (firstrun.AppZone): changed only for a device elsewhere.
			return tr("firstrun_title_zone"), []string{
				fmt.Sprintf(tr("firstrun_zone_is"), zoneValue()),
				fmt.Sprintf(tr("firstrun_zone_now"), at),
				tr("firstrun_zone_not_nl"),
			}, ""
		}
		return tr("firstrun_title_zone"), []string{
			fmt.Sprintf(tr("firstrun_zone_is"), zoneValue()),
			fmt.Sprintf(tr("firstrun_zone_clock"), at),
		}, ""
	case frName:
		if v.standalone {
			// The name, and the place the weather is for, found by the weather's own search.
			// No lines: the two fields take the card (frFields).
			title := tr("firstrun_title_name_place")
			if v.renaming {
				return title, []string{fmt.Sprintf(tr("firstrun_name_is"), v.name), tr("firstrun_renaming")}, ""
			}
			return title, nil, ""
		}
		// One line: the rooms take the rest of the card.
		title := tr("firstrun_title_name")
		switch {
		case v.renaming:
			return title, []string{fmt.Sprintf(tr("firstrun_name_is"), v.name), tr("firstrun_renaming")}, ""
		case v.home:
			return title, []string{fmt.Sprintf(tr("firstrun_name_is"), v.name), tr("firstrun_room_from_home")}, ""
		case v.room == "":
			return title, []string{fmt.Sprintf(tr("firstrun_name_which_room"), v.name)}, ""
		}
		return title, []string{fmt.Sprintf(tr("firstrun_name_and_room"), v.name, v.room)}, ""
	case frHome:
		switch {
		case v.homeJust:
			return "Home Assistant", []string{tr("firstrun_home_added_going")}, ""
		case v.home:
			return "Home Assistant", []string{tr("firstrun_home_added")}, ""
		case v.wifi.Address == "":
			return "Home Assistant", []string{tr("firstrun_home_no_network")}, ""
		case v.unkeyed:
			return "Home Assistant", []string{tr("firstrun_home_add_it")}, tr("firstrun_home_unkeyed_note")
		case !v.adopt.IsZero():
			left := max(1, int(v.adopt.Sub(now).Minutes()+0.999))
			return "Home Assistant", []string{
				tr("firstrun_home_add_it"),
				fmt.Sprintf(tr("firstrun_home_open_d"), left),
			}, tr("firstrun_home_adopt_note")
		case v.showKey && v.key != "":
			return "Home Assistant", []string{fmt.Sprintf(tr("firstrun_home_esphome"), v.wifi.Address)}, ""
		}
		return "Home Assistant", []string{tr("firstrun_home_choose"), tr("firstrun_home_alone")}, ""
	case frUpdates:
		if v.standalone {
			switch {
			case v.installing:
				return tr("firstrun_title_updates"), []string{fmt.Sprintf(tr("firstrun_updates_installing"), v.offered)}, ""
			case !v.checked:
				return tr("firstrun_title_updates"), []string{tr("firstrun_updates_looking")}, ""
			}
			return tr("firstrun_title_updates"), []string{
				fmt.Sprintf(tr("firstrun_updates_ready_now"), v.offered),
				tr("firstrun_updates_always"),
			}, ""
		}
		var lines []string
		switch {
		case !v.checked:
			lines = append(lines, tr("firstrun_updates_looking"))
		case v.offered == "":
			lines = append(lines, tr("firstrun_updates_current"))
		case v.auto:
			lines = append(lines, fmt.Sprintf(tr("firstrun_updates_tonight"), v.offered))
		default:
			lines = append(lines, fmt.Sprintf(tr("firstrun_updates_ready"), v.offered))
		}
		if v.auto {
			lines = append(lines, tr("firstrun_updates_auto"))
		} else {
			lines = append(lines, tr("firstrun_updates_manual"))
		}
		return tr("firstrun_title_updates"), lines, ""
	case frSound:
		return tr("firstrun_title_sound"), []string{tr("firstrun_sound_played")}, ""
	}
	return "", nil, ""
}

// frRoomsShown is whether the name step shows the rooms to choose from: not once Home Assistant has the
// device (it names the room), while it renames, or in a standalone first run, which asks for a place.
func frRoomsShown(v firstRunView) bool {
	return v.step == frName && !v.home && !v.renaming && !v.standalone
}

// frCardFill is first run's card: a little off the ground, or a brand theme's panel.
func frCardFill() color.RGBA {
	if flat() {
		return brand.panel
	}
	return shift(walnut, 10)
}

// frFieldsShown is whether the name step shows its two fields, the name and the place: a standalone
// first run's, while it is not renaming.
func frFieldsShown(v firstRunView) bool {
	return v.step == frName && v.standalone && !v.renaming
}

// frFieldRects are the name step's fields, the name's and the place's, a row each under the title, and
// where their labels' column ends.
func (r *renderer) frFieldRects() (name, place image.Rectangle, labels int) {
	rows, labels := r.frRows(tr("firstrun_field_name"), tr("firstrun_field_place"))
	return rows[0], rows[1], labels
}

// frRows are a step's rows of fields under the title, one for each label, the labels in a column on the
// left; and where that column ends.
func (r *renderer) frRows(labels ...string) (rows []image.Rectangle, end int) {
	r.useFont()
	left := r.margin + r.s(40)
	right := r.w - r.margin - r.s(40)
	end = left
	for _, l := range labels {
		end = max(end, left+r.width(r.body, l))
	}
	end += r.s(24)
	h, gap, top := r.s(56), r.s(12), r.s(146)
	for i := range labels {
		y := top + i*(h+gap)
		rows = append(rows, image.Rect(end, y, right, y+h))
	}
	return rows, end
}

// frGround is under a step: the card, or in a brand theme the whole screen in its panel color, as the
// app's own pages are.
func (r *renderer) frGround() {
	if flat() {
		fillCanvas(r.dst, brand.panel)
		return
	}
	r.bevel(image.Rect(r.margin, r.s(40), r.w-r.margin, r.h-r.s(40)), frCardFill(), true)
}

// frBox draws a field: a box with text in it, its edge in edge, and for a list to choose from a mark
// that it opens one.
func (r *renderer) frBox(box image.Rectangle, text string, col, edge color.RGBA, list bool) {
	if flat() {
		rad := float64(r.s(brandRadBase))
		r.roundFill(box, rad, brand.panel, brand.panel)
		r.roundStroke(box, rad, r.outline(), edge)
	} else {
		r.bevel(box, shift(walnut, -6), false)
		if edge != r.controlRule() {
			r.roundStroke(box, 0, 2, edge)
		}
	}
	room := box.Dx() - r.s(40)
	if list {
		// A small triangle pointing down, at the right.
		h := r.s(7)
		cx, top := box.Max.X-r.s(24), box.Min.Y+box.Dy()/2-h/2
		for i := 0; i < h; i++ {
			r.span(top+i, cx-(h-i), cx+(h-i), dim)
		}
		room -= r.s(32)
	}
	// Long words, cut to the box.
	if r.width(r.body, text) > room {
		rs := []rune(text)
		for len(rs) > 1 && r.width(r.body, string(rs)+"…") > room {
			rs = rs[:len(rs)-1]
		}
		text = strings.TrimRight(string(rs), " ,") + "…"
	}
	r.text(r.body, text, box.Min.X+r.s(20), box.Min.Y+box.Dy()/2+r.s(10), col)
}

// frLangFieldsShown is whether the language step shows its fields: a standalone first run's.
func frLangFieldsShown(v firstRunView) bool { return v.step == frLanguage && v.standalone }

// frLangRows are the standalone language step's rows: the language, the clock and the time zone.
func (r *renderer) frLangRows() []image.Rectangle {
	rows, _ := r.frRows(tr("firstrun_field_language"), tr("firstrun_field_clock"), tr("firstrun_field_zone"))
	return rows
}

// frClockRects are the clock row's two choices, 24 hours first, each its round button and its words.
func (r *renderer) frClockRects(row image.Rectangle) [2]image.Rectangle {
	x := row.Min.X
	var out [2]image.Rectangle
	for i, l := range []string{tr("firstrun_clock_24"), tr("firstrun_clock_12")} {
		w := r.s(36) + r.width(r.body, l) + r.s(16)
		out[i] = image.Rect(x, row.Min.Y, x+w, row.Max.Y)
		x += w + r.s(32)
	}
	return out
}

// frLangFields draws the standalone language step: the language and the time zone as lists to choose
// from, the clock as two round buttons, and under them why the zone would be changed.
func (r *renderer) frLangFields(v firstRunView, now time.Time) {
	rows := r.frLangRows()
	left := r.margin + r.s(40)
	for i, l := range []string{tr("firstrun_field_language"), tr("firstrun_field_clock"), tr("firstrun_field_zone")} {
		r.text(r.body, l, left, rows[i].Min.Y+rows[i].Dy()/2+r.s(10), cream)
	}
	lang := ""
	for _, l := range frLangs {
		if l.Code == v.lang {
			lang = frLangLabel(l)
		}
	}
	r.frBox(rows[0], lang, cream, r.controlRule(), true)
	on, ring := amber, r.controlRule()
	if flat() {
		on = brand.primary
	}
	for i, b := range r.frClockRects(rows[1]) {
		chosen := (i == 0) == v.clock24
		d := r.s(28)
		c := image.Rect(b.Min.X, b.Min.Y+(b.Dy()-d)/2, b.Min.X+d, b.Min.Y+(b.Dy()+d)/2)
		edge := ring
		if chosen {
			edge = on
		}
		r.roundStroke(c, float64(d)/2, r.outline(), edge)
		if chosen {
			dot := c.Inset(r.s(7))
			r.roundFill(dot, float64(dot.Dx())/2, on, on)
		}
		label := tr("firstrun_clock_24")
		if i == 1 {
			label = tr("firstrun_clock_12")
		}
		r.text(r.body, label, c.Max.X+r.s(12), b.Min.Y+b.Dy()/2+r.s(10), cream)
	}
	at := now.Format("3:04 PM")
	if v.clock24 {
		at = now.Format("15:04")
	}
	r.frBox(rows[2], zoneValue()+"  ·  "+at, cream, r.controlRule(), true)
	// Why the zone would be changed, beside Next.
	room := r.frButtonRects(firstRunButtons(v))[0].Min.X - r.s(24) - left
	y := rows[2].Max.Y + r.s(32)
	for _, line := range r.wrapLines(r.small, tr("firstrun_zone_not_nl"), room) {
		r.text(r.small, line, left, y, dim)
		y += r.s(30)
	}
}

// frFields draws the name step's fields: each a box with what is saved in it, or what to tap it for,
// and what Next found empty said under them.
func (r *renderer) frFields(v firstRunView) {
	nameBox, placeBox, _ := r.frFieldRects()
	left := r.margin + r.s(40)
	name, nameCol := v.name, cream
	if !v.named {
		name, nameCol = tr("firstrun_field_name_empty"), dim
	}
	place, placeCol := v.place, cream
	if place == "" {
		place, placeCol = tr("firstrun_field_place_empty"), dim
	}
	for _, f := range []struct {
		label, text string
		box         image.Rectangle
		col         color.RGBA
		missing     bool
	}{
		{tr("firstrun_field_name"), name, nameBox, nameCol, v.missing == "name"},
		{tr("firstrun_field_place"), place, placeBox, placeCol, v.missing == "place"},
	} {
		base := f.box.Min.Y + f.box.Dy()/2 + r.s(10)
		r.text(r.body, f.label, left, base, cream)
		edge := r.controlRule()
		if f.missing {
			edge = frErrorColor()
		}
		r.frBox(f.box, f.text, f.col, edge, false)
	}
	if v.missing != "" {
		msg := tr("firstrun_field_name_needed")
		if v.missing == "place" {
			msg = tr("firstrun_field_place_needed")
		}
		r.text(r.small, msg, placeBox.Min.X, placeBox.Max.Y+r.s(34), frErrorColor())
	}
}

// frErrorColor is what says a field is still empty: a brand theme's error color, else the accent.
func frErrorColor() color.RGBA {
	if flat() {
		return brand.errorC
	}
	return amber
}
