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
	appLink = func() (app.State, string) { return app.Running, sock }
	t.Cleanup(func() { appLink = was })

	hello := make(chan map[string]any, 1)
	touched := make(chan map[string]any, 1)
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
		time.Sleep(time.Second)
	}()

	f := &Feature{}
	f.Stream(32, 32)
	t.Cleanup(f.Close)
	h := <-hello
	if h["protocol"] != float64(app.Protocol) || h["w"] != float64(32) || h["h"] != float64(32) {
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
