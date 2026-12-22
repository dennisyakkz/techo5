//go:build !dot && !spot && !panel

package dashboard

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"image/color"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/app"
)

// rawMessage is a kindRaw of a w by h rectangle at x, y, all of one color, framed as a server sends it.
func rawMessage(x, y, w, h int, c color.RGBA) []byte {
	msg := make([]byte, 4+1+8+w*h*4)
	binary.BigEndian.PutUint32(msg, uint32(len(msg)-4))
	msg[4] = kindRaw
	for i, v := range []int{x, y, w, h} {
		binary.BigEndian.PutUint16(msg[5+2*i:], uint16(v))
	}
	for i := 13; i < len(msg); i += 4 {
		msg[i], msg[i+1], msg[i+2], msg[i+3] = c.R, c.G, c.B, 0 // the fourth byte is not looked at
	}
	return msg
}

// The App mode reaches the app over its socket: the hello says the protocol and the size, the app's raw
// pixels are drawn where it put them, and a touch goes back to it.
func TestTheAppIsStreamedOverItsSocket(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	if err := config.Set().Dashboard().Mode(config.DashboardApp); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(t.TempDir(), "app.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	was := appLink
	appLink = func() (app.State, string, uint64) { return app.Running, sock, 1 }
	t.Cleanup(func() { appLink = was })

	hello := make(chan map[string]any, 1)
	touched := make(chan map[string]any, 1)
	looked := make(chan map[string]any, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		var h map[string]any
		line, _ := r.ReadBytes('\n')
		_ = json.Unmarshal(line, &h)
		hello <- h
		_, _ = c.Write(rawMessage(0, 0, 32, 32, color.RGBA{0, 0, 0, 0}))
		_, _ = c.Write(rawMessage(4, 6, 2, 3, color.RGBA{200, 10, 20, 0}))
		var tch map[string]any
		line, _ = r.ReadBytes('\n')
		_ = json.Unmarshal(line, &tch)
		touched <- tch
		var look map[string]any
		line, _ = r.ReadBytes('\n')
		_ = json.Unmarshal(line, &look)
		looked <- look
		time.Sleep(time.Second)
	}()

	f := &Feature{}
	f.Stream(32, 32)
	t.Cleanup(f.Close)
	h := <-hello
	if h["protocol"] != float64(app.Protocol) || h["w"] != float64(32) || h["h"] != float64(32) || h["look"] != LookLight {
		t.Errorf("hello %v", h)
	}
	for end := time.Now().Add(5 * time.Second); f.Stream(32, 32).Version < 2; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the pictures never came: %+v", f.Stream(32, 32))
		}
	}
	f.mu.Lock()
	frame := f.stream.frame
	f.mu.Unlock()
	if got := frame.RGBAAt(5, 8); got != (color.RGBA{200, 10, 20, 0xff}) {
		t.Errorf("inside the rectangle %v", got)
	}
	if got := frame.RGBAAt(6, 6); got != (color.RGBA{0, 0, 0, 0xff}) {
		t.Errorf("beside it %v", got)
	}
	f.Touch("tap", 3, 4)
	select {
	case tch := <-touched:
		if tch["t"] != "tap" || tch["x"] != float64(3) || tch["y"] != float64(4) {
			t.Errorf("touch %v", tch)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the touch never reached the app")
	}
	// The screen going dark is sent at once; saying the same again sends nothing.
	f.SetLook(true)
	f.SetLook(true)
	select {
	case l := <-looked:
		if l["t"] != "look" || l["mode"] != LookDark {
			t.Errorf("look %v", l)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the look never reached the app")
	}
}

// Raw pixels that do not fill their rectangle, or a rectangle off the screen, draw nothing.
func TestBadRawPixelsAreNotDrawn(t *testing.T) {
	s := &stream{f: &Feature{}, w: 16, h: 16}
	s.paintRaw(rawMessage(10, 10, 8, 8, color.RGBA{1, 2, 3, 0})[5:]) // past the edge
	m := rawMessage(0, 0, 4, 4, color.RGBA{1, 2, 3, 0})
	s.paintRaw(m[5 : len(m)-4]) // a pixel short
	if s.view.Ready {
		t.Error("something was drawn")
	}
}

// problemMessage is a kind 2 problem framed as an app sends it.
func problemMessage(text string) []byte {
	msg := make([]byte, 5+len(text))
	binary.BigEndian.PutUint32(msg, uint32(1+len(text)))
	msg[4] = kindProblem
	copy(msg[5:], text)
	return msg
}

// An app that speaks only version 1 refuses the version 2 hello, with a problem and by hanging up; it is
// greeted again with version 1 and runs. An app whose first word is a problem but that stays connected
// has not refused anything, and keeps the newest version.
func TestAnOlderAppIsGreetedInItsVersion(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	if err := config.Set().Dashboard().Mode(config.DashboardApp); err != nil {
		t.Fatal(err)
	}
	sock := filepath.Join(t.TempDir(), "app.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	was := appLink
	appLink = func() (app.State, string, uint64) { return app.Running, sock, 7 }
	t.Cleanup(func() { appLink = was })

	hellos := make(chan float64, 8)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			var h map[string]any
			line, _ := bufio.NewReader(c).ReadBytes('\n')
			_ = json.Unmarshal(line, &h)
			v, _ := h["protocol"].(float64)
			hellos <- v
			if v != 1 {
				_, _ = c.Write(problemMessage("This app speaks protocol 1."))
				c.Close()
				continue
			}
			_, _ = c.Write(rawMessage(0, 0, 8, 8, color.RGBA{1, 2, 3, 0}))
			time.Sleep(time.Second)
			c.Close()
		}
	}()

	f := &Feature{}
	f.Stream(8, 8)
	t.Cleanup(f.Close)
	// Greeted down from this version, one at a time, to the app's.
	var wants []float64
	for v := app.Protocol; v >= 1; v-- {
		wants = append(wants, float64(v))
	}
	for i, want := range wants {
		select {
		case v := <-hellos:
			if v != want {
				t.Fatalf("hello %d said protocol %v, want %v", i, v, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no hello %d", i)
		}
	}
	if v := appHello.version(7); v != 1 {
		t.Errorf("this run is greeted with %d, want 1", v)
	}
	if v := appHello.version(8); v != app.Protocol {
		t.Errorf("the next run is greeted with %d, want %d", v, app.Protocol)
	}
}
