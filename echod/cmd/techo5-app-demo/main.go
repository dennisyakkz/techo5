// Command techo5-app-demo is the smallest app there is for the Show's App dashboard
// (docs/app-screen-protocol.md): a counter to tap, a field typed into with the device's keyboard, and a
// strip to drag. It is the protocol's reference from the app's side and a way to try the device without
// the app it is for, not a starting point to build on.
//
//	techo5-app-demo [-socket path]
//
// On a device, put it at /data/techo5-app/bin/app and the daemon runs it. Without one, run it under
// techo5-app-fake.
package main

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"log"
	"net"
	"os"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// The kinds of message an app sends: the dashcast protocol's, and kindRaw, which only an app on the
// device sends.
const (
	kindProblem  = 2
	kindKeyboard = 5
	kindRaw      = 7
)

type hello struct {
	Protocol int    `json:"protocol"`
	Name     string `json:"name"`
	W        int    `json:"w"`
	H        int    `json:"h"`
}

// event is a line from the device: a touch (t is tap, down, move or up) or a key (text or key).
type event struct {
	T string `json:"t"`
	X int    `json:"x"`
	Y int    `json:"y"`
	S string `json:"s"`
	K string `json:"k"`
}

// state is the demo's own, kept across connections: the device connects while the page is up and lets
// go a while after it goes.
type state struct {
	mu      sync.Mutex
	count   int
	text    string
	editing string
	typing  bool
	drag    int // where the strip's knob is, 0 to 1000
}

func main() {
	socket := flag.String("socket", os.Getenv("TECHO5_APP_SOCKET"), "the socket to listen on")
	flag.Parse()
	if *socket == "" {
		log.Fatal("no socket: set TECHO5_APP_SOCKET or -socket")
	}
	_ = os.Remove(*socket)
	ln, err := net.Listen("unix", *socket)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("demo: listening on %s (protocol %s, OS %s)", *socket, os.Getenv("TECHO5_APP_PROTOCOL"), os.Getenv("TECHO5_OS_VERSION"))
	st := &state{drag: 500}
	for {
		c, err := ln.Accept()
		if err != nil {
			log.Fatal(err)
		}
		serve(c, st) // one page at a time: the device connects once
	}
}

func serve(c net.Conn, st *state) {
	defer c.Close()
	r := bufio.NewReader(c)
	line, err := r.ReadBytes('\n')
	if err != nil {
		return
	}
	var h hello
	if json.Unmarshal(line, &h) != nil || h.W <= 0 || h.H <= 0 {
		return
	}
	// Version 2 only added the share directory, which this app does not use, so it speaks both.
	if h.Protocol != 1 && h.Protocol != 2 {
		send(c, kindProblem, []byte("This app speaks protocols 1 and 2; the device speaks another."))
		return
	}
	log.Printf("demo: %s connected, %dx%d", h.Name, h.W, h.H)
	frame := image.NewRGBA(image.Rect(0, 0, h.W, h.H))
	paint := func() {
		st.mu.Lock()
		draw1(frame, st)
		st.mu.Unlock()
		sendRaw(c, frame, frame.Rect) // the whole screen; an app may send only what changed
	}
	paint() // every connection starts with a whole screen: the device has nothing of the last one
	var down image.Point
	for {
		line, err := r.ReadBytes('\n')
		if err != nil {
			log.Printf("demo: the device let go: %v", err)
			return
		}
		var e event
		if json.Unmarshal(line, &e) != nil {
			continue
		}
		st.mu.Lock()
		switch e.T {
		case "down":
			down = image.Pt(e.X, e.Y)
		case "move":
			if down.In(stripRect(h.W, h.H)) {
				st.drag = clamp((e.X-stripRect(h.W, h.H).Min.X)*1000/stripRect(h.W, h.H).Dx(), 0, 1000)
			}
		case "tap", "up":
			p := image.Pt(e.X, e.Y)
			if e.T == "up" && (abs(p.X-down.X) > 20 || abs(p.Y-down.Y) > 20) {
				break // a drag, not a press
			}
			switch {
			case p.In(buttonRect(h.W, h.H)):
				st.count++
			case p.In(fieldRect(h.W, h.H)):
				st.typing, st.editing = true, st.text
				f, _ := json.Marshal(map[string]any{"up": true, "kind": "text", "value": st.text, "label": "Say something"})
				send(c, kindKeyboard, f)
			}
		case "text":
			st.editing += e.S
		case "key":
			switch e.K {
			case "Backspace":
				if r := []rune(st.editing); len(r) > 0 {
					st.editing = string(r[:len(r)-1])
				}
			case "Enter":
				st.text = st.editing
			case "done":
				st.typing = false
			}
		}
		st.mu.Unlock()
		paint()
	}
}

func buttonRect(w, h int) image.Rectangle { return image.Rect(w/2-150, h/4, w/2+150, h/4+120) }
func fieldRect(w, h int) image.Rectangle  { return image.Rect(w/2-300, h/2, w/2+300, h/2+70) }
func stripRect(w, h int) image.Rectangle  { return image.Rect(w/2-300, h*3/4, w/2+300, h*3/4+40) }

func draw1(dst *image.RGBA, st *state) {
	w, h := dst.Rect.Dx(), dst.Rect.Dy()
	fill(dst, dst.Rect, color.RGBA{0x1d, 0x2b, 0x3a, 0xff})
	text(dst, 40, 50, "techo5-app-demo", color.RGBA{0xee, 0xee, 0xee, 0xff})
	fill(dst, buttonRect(w, h), color.RGBA{0x2e, 0x7d, 0x32, 0xff})
	b := buttonRect(w, h)
	text(dst, b.Min.X+30, b.Min.Y+65, fmt.Sprintf("Tapped %d times", st.count), color.White)
	f := fieldRect(w, h)
	fill(dst, f, color.RGBA{0x33, 0x44, 0x55, 0xff})
	shown := st.text
	if st.typing {
		shown = st.editing + "_"
	}
	if shown == "" {
		shown = "(tap to type)"
	}
	text(dst, f.Min.X+20, f.Min.Y+42, shown, color.White)
	s := stripRect(w, h)
	fill(dst, s, color.RGBA{0x33, 0x44, 0x55, 0xff})
	x := s.Min.X + st.drag*s.Dx()/1000
	fill(dst, image.Rect(x-15, s.Min.Y-10, x+15, s.Max.Y+10), color.RGBA{0xff, 0xb3, 0x00, 0xff})
}

func fill(dst *image.RGBA, r image.Rectangle, c color.Color) {
	draw.Draw(dst, r, image.NewUniform(c), image.Point{}, draw.Src)
}

func text(dst *image.RGBA, x, y int, s string, c color.Color) {
	(&font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: basicfont.Face7x13, Dot: fixed.P(x, y)}).DrawString(s)
}

// send writes one message: its length, its kind, then what it carries.
func send(c net.Conn, kind byte, payload []byte) {
	msg := make([]byte, 5+len(payload))
	binary.BigEndian.PutUint32(msg, uint32(1+len(payload)))
	msg[4] = kind
	copy(msg[5:], payload)
	_, _ = c.Write(msg)
}

// sendRaw sends the part r of img as kindRaw: x, y, width and height, then the pixels row by row.
func sendRaw(c net.Conn, img *image.RGBA, r image.Rectangle) {
	p := make([]byte, 8+r.Dx()*r.Dy()*4)
	for i, v := range []int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()} {
		binary.BigEndian.PutUint16(p[2*i:], uint16(v))
	}
	o := 8
	for y := r.Min.Y; y < r.Max.Y; y++ {
		o += copy(p[o:], img.Pix[img.PixOffset(r.Min.X, y):img.PixOffset(r.Max.X, y)])
	}
	send(c, kindRaw, p)
}

func clamp(v, lo, hi int) int { return max(lo, min(v, hi)) }

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
