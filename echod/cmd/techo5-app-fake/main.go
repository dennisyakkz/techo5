// Command techo5-app-fake is the Show's App dashboard without a device, for the app's own developers
// (docs/app-screen-protocol.md). It runs the app with the daemon's own supervisor (feature/app), so the
// environment, the restarts, updating with exit code 75 and going back to the version before are the
// device's; it connects to the app's socket as the device does; and it shows the app's screen in a
// browser, a mouse standing in for a finger and the browser's keyboard for the device's.
//
//	techo5-app-fake -app ./bin/app [-dir ./app-fake] [-size 1280x800] [-listen 127.0.0.1:8080] [-protocol 1]
//	techo5-app-fake -socket /path/app.sock      # an app started by hand, with TECHO5_APP_SOCKET set
//
// With -app, the program is copied to <dir>/bin/app at every start, so a new build is taken by starting
// the fake again; its data lives in <dir>/data and its output in <dir>/app.log. Then open the address it
// prints. A click is a tap; a press held or dragged is down, moves and up, as the device sends them.
package main

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/app"
	"github.com/HuskerMinion/techo5/echod/internal/lib/appauth"
	"github.com/HuskerMinion/techo5/echod/internal/lib/glance"
)

// The kinds the device takes from an app (feature/dashboard stream.go).
const (
	kindPicture  = 1
	kindProblem  = 2
	kindHalf     = 3
	kindKeyboard = 5
	kindAlive    = 6
	kindRaw      = 7
)

//go:embed page.html
var page []byte

// screen is what the device would show, and the connection the app's page is on.
type screen struct {
	mu        sync.Mutex
	changed   *sync.Cond
	w, h      int
	protocol  int
	frame     *image.RGBA
	version   uint64
	connected bool
	problem   string
	field     json.RawMessage
	fieldSeq  uint64
	conn      net.Conn
}

func main() {
	appPath := flag.String("app", "", "the app to run, as the device would")
	dir := flag.String("dir", "app-fake", "where the app and its data live, with -app")
	socket := flag.String("socket", "", "an app's socket, for an app started by hand")
	size := flag.String("size", "1280x800", "the screen: the 2nd gen Show 8's is 1280x800")
	listen := flag.String("listen", "127.0.0.1:8080", "where the browser page is served")
	protocol := flag.Int("protocol", app.Protocol, "the protocol version the hello says, to try an app with an older one")
	flag.Parse()

	w, h, err := parseSize(*size)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	sock := *socket
	supDone := make(chan struct{})
	switch {
	case *appPath != "":
		abs, _ := filepath.Abs(*dir)
		files := app.Files{Dir: abs, Socket: filepath.Join(abs, "app.sock")}
		if err := install(*appPath, files.Current()); err != nil {
			log.Fatal(err)
		}
		sup := &app.Supervisor{Files: files, OSVersion: "fake"}
		go func() { sup.Run(ctx); close(supDone) }()
		sock = files.Socket
		log.Printf("running %s from %s; its output is in %s", *appPath, files.Current(), files.Log())
		go watchGlance(ctx, files.Glance())
		go watchAuth(ctx, files.Auth())
	case sock == "":
		log.Fatal("give -app to run an app, or -socket for one started by hand")
	default:
		close(supDone)
	}

	s := &screen{w: w, h: h, protocol: *protocol, frame: image.NewRGBA(image.Rect(0, 0, w, h))}
	s.changed = sync.NewCond(&s.mu)
	go s.connectLoop(ctx, sock)

	http.HandleFunc("/", func(rw http.ResponseWriter, _ *http.Request) {
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = rw.Write(page)
	})
	http.HandleFunc("/frame.png", s.servePNG)
	http.HandleFunc("/state", s.serveState)
	http.HandleFunc("/send", s.serveSend)
	srv := &http.Server{Addr: *listen}
	go func() { <-ctx.Done(); srv.Close() }()
	log.Printf("the screen: http://%s", *listen)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		stop()
		<-supDone
		log.Fatal(err)
	}
	<-supDone // the app is stopped as the device stops it, not left running
}

func parseSize(s string) (int, int, error) {
	a, b, ok := strings.Cut(s, "x")
	w, err1 := strconv.Atoi(a)
	h, err2 := strconv.Atoi(b)
	if !ok || err1 != nil || err2 != nil || w <= 0 || h <= 0 {
		return 0, 0, fmt.Errorf("size %q is not WxH", s)
	}
	return w, h, nil
}

// install copies the app to where the supervisor runs it from, renamed in so it is never half there.
func install(from, to string) error {
	b, err := os.ReadFile(from)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(to+".part", b, 0o755); err != nil {
		return err
	}
	return os.Rename(to+".part", to)
}

// connectLoop connects to the app as the device does, again whenever the connection goes.
func (s *screen) connectLoop(ctx context.Context, sock string) {
	for ctx.Err() == nil {
		c, err := net.DialTimeout("unix", sock, time.Second)
		if err != nil {
			time.Sleep(300 * time.Millisecond)
			continue
		}
		err = s.talk(c)
		log.Printf("the app's connection ended: %v", err)
		s.mu.Lock()
		s.connected, s.conn, s.field = false, nil, nil
		s.version++
		s.changed.Broadcast()
		s.mu.Unlock()
		time.Sleep(300 * time.Millisecond)
	}
}

func (s *screen) talk(c net.Conn) error {
	defer c.Close()
	hello, _ := json.Marshal(map[string]any{"protocol": s.protocol, "name": "techo5-app-fake", "w": s.w, "h": s.h})
	if _, err := c.Write(append(hello, '\n')); err != nil {
		return err
	}
	s.mu.Lock()
	s.connected, s.conn, s.problem = true, c, ""
	s.version++
	s.changed.Broadcast()
	s.mu.Unlock()

	r := bufio.NewReaderSize(c, 256<<10)
	var hdr [4]byte
	for {
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return err
		}
		n := binary.BigEndian.Uint32(hdr[:])
		if n == 0 || n > uint32(9+s.w*s.h*4) {
			return fmt.Errorf("a message of %d bytes: the device would drop the connection", n)
		}
		msg := make([]byte, n)
		if _, err := io.ReadFull(r, msg); err != nil {
			return err
		}
		s.take(msg)
	}
}

// take is one message from the app, checked as the device checks it.
func (s *screen) take(msg []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch msg[0] {
	case kindRaw:
		b := msg[1:]
		if len(b) < 8 {
			log.Print("kindRaw shorter than its header: not drawn")
			return
		}
		x, y := int(binary.BigEndian.Uint16(b[0:2])), int(binary.BigEndian.Uint16(b[2:4]))
		w, h := int(binary.BigEndian.Uint16(b[4:6])), int(binary.BigEndian.Uint16(b[6:8]))
		px := b[8:]
		if w == 0 || h == 0 || x+w > s.w || y+h > s.h || len(px) != w*h*4 {
			log.Printf("kindRaw %dx%d at %d,%d with %d bytes: not drawn, as on the device", w, h, x, y, len(px))
			return
		}
		for row := 0; row < h; row++ {
			dst := s.frame.Pix[s.frame.PixOffset(x, y+row):s.frame.PixOffset(x+w, y+row)]
			copy(dst, px[row*w*4:(row+1)*w*4])
			for i := 3; i < len(dst); i += 4 {
				dst[i] = 0xff
			}
		}
	case kindPicture, kindHalf:
		if len(msg) < 5 {
			return
		}
		at := image.Pt(int(binary.BigEndian.Uint16(msg[1:3])), int(binary.BigEndian.Uint16(msg[3:5])))
		img, err := jpeg.Decode(bytes.NewReader(msg[5:]))
		if err != nil {
			log.Printf("a picture that is no JPEG: %v", err)
			return
		}
		if msg[0] == kindHalf {
			log.Print("kindHalf is drawn at its own size here; the device doubles it")
		}
		draw.Draw(s.frame, image.Rectangle{Min: at, Max: at.Add(img.Bounds().Size())}, img, img.Bounds().Min, draw.Src)
	case kindProblem:
		s.problem = string(msg[1:])
	case kindKeyboard:
		s.field = append(json.RawMessage(nil), msg[1:]...)
		s.fieldSeq++
	case kindAlive:
		return
	default:
		log.Printf("a message of kind %d, which the device ignores", msg[0])
		return
	}
	s.version++
	s.changed.Broadcast()
}

func (s *screen) servePNG(rw http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	var b bytes.Buffer
	err := png.Encode(&b, s.frame)
	s.mu.Unlock()
	if err != nil {
		http.Error(rw, err.Error(), 500)
		return
	}
	rw.Header().Set("Content-Type", "image/png")
	rw.Header().Set("Cache-Control", "no-store")
	_, _ = rw.Write(b.Bytes())
}

// serveState waits until there is something newer than ?v=, or 20 seconds, and says what there is.
func (s *screen) serveState(rw http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseUint(r.URL.Query().Get("v"), 10, 64)
	timeout := time.AfterFunc(20*time.Second, func() { s.mu.Lock(); s.changed.Broadcast(); s.mu.Unlock() })
	defer timeout.Stop()
	end := time.Now().Add(20 * time.Second)
	s.mu.Lock()
	for s.version <= since && time.Now().Before(end) && r.Context().Err() == nil {
		s.changed.Wait()
	}
	out := map[string]any{"v": s.version, "w": s.w, "h": s.h, "connected": s.connected, "problem": s.problem,
		"field": s.field, "fieldSeq": s.fieldSeq}
	s.mu.Unlock()
	rw.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(rw).Encode(out)
}

// serveSend passes a line from the page - a touch or a key - to the app, as the device writes it.
func (s *screen) serveSend(rw http.ResponseWriter, r *http.Request) {
	var line map[string]any
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&line); err != nil {
		http.Error(rw, err.Error(), 400)
		return
	}
	s.mu.Lock()
	c := s.conn
	s.mu.Unlock()
	if c == nil {
		http.Error(rw, "no app connected", 409)
		return
	}
	b, _ := json.Marshal(line)
	_ = c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Write(append(b, '\n')); err != nil {
		http.Error(rw, err.Error(), 502)
		return
	}
	rw.WriteHeader(204)
}

// watchAuth reads the app's auth file as the device does, and says what the device makes of it each time
// that changes: whether voice could use it, and until when, never the token (docs/app-screen-protocol.md,
// "The auth file").
func watchAuth(ctx context.Context, path string) {
	said := ""
	for ctx.Err() == nil {
		f, err := appauth.Read(path)
		var say string
		switch {
		case errors.Is(err, os.ErrNotExist):
			say = "auth: no file; voice from the app's server is off"
		case err != nil:
			say = fmt.Sprintf("auth: refused, voice from the app's server is off: %v", err)
		case f.Voice == nil:
			say = "auth: no voice login; voice from the app's server is off"
		case !f.Voice.Valid(time.Now()):
			say = fmt.Sprintf("auth: the voice login for %s has EXPIRED (%s)", f.Voice.URL, f.Voice.ExpiresAt.Format(time.RFC3339))
		default:
			say = fmt.Sprintf("auth: voice at %s, good until %s", f.Voice.URL, f.Voice.ExpiresAt.Format(time.RFC3339))
		}
		if say != said {
			log.Print(say)
			said = say
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}

// watchGlance reads the app's glance file as the device does, and says what the device makes of it each
// time it changes: what it would show, or why it would show nothing (docs/app-screen-protocol.md, "The
// glance file").
func watchGlance(ctx context.Context, path string) {
	src := &glance.Source{Path: path}
	said := ""
	for ctx.Err() == nil {
		now := time.Now()
		f, err := src.Get(now)
		var say string
		switch {
		case errors.Is(err, os.ErrNotExist):
			say = "glance: no file; the home screen shows nothing of the app"
		case err != nil:
			say = fmt.Sprintf("glance: refused, the home screen shows nothing of the app: %v", err)
		default:
			tasks, items := 0, 0
			for _, d := range f.Days {
				tasks, items = tasks+len(d.Tasks), items+len(d.Agenda)
			}
			say = fmt.Sprintf("glance: %s, %d days, %d tasks, %d agenda items, offline %v, written %s",
				f.App, len(f.Days), tasks, items, f.Offline, f.UpdatedAt.Format(time.RFC3339))
			if _, ok := f.On(now); !ok {
				say += "; nothing for today"
			}
			if f.Stale(now) {
				say += "; STALE (written more than 30 minutes ago)"
			}
		}
		if say != said {
			log.Print(say)
			said = say
		}
		select {
		case <-ctx.Done():
		case <-time.After(2 * time.Second):
		}
	}
}
