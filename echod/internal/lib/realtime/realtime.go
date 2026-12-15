// Package realtime is a speech-to-speech session with a model: the microphone goes up as it is heard, and
// the answer comes back as speech, as it is made, with no speech-to-text or text-to-speech in between.
// OpenAI's Realtime API and xAI's (which speaks the same events) and Google's Gemini Live are spoken here.
//
// The device decides when somebody has finished speaking, as it does for every other assistant: the
// provider's own detection of speech is turned off, and EndOfSpeech asks for the answer. That keeps the
// turn, the follow-up and the stop word the device's, whoever answers.
//
// Only the functions a session is given are offered to the model, and none of a provider's own tools (a
// web search of its own, code, files) are ever turned on: what a turn may do is decided on the device.
package realtime

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Providers.
const (
	OpenAI = "openai"
	XAI    = "xai"
	Gemini = "gemini"
	// App is the server of the app on the device (feature/app), which speaks OpenAI's events: its address
	// and its login come from the app (lib/appauth), as Endpoint and Key, never from the setup page.
	App = "app"
)

// Function is a function the model may call.
type Function struct {
	Name        string
	Description string
	Parameters  map[string]any
}

// Config is a session to open.
type Config struct {
	Provider string
	Key      string
	// Endpoint, when set, is used in place of the provider's own address: a relay on the home network
	// that holds the key, say. The key is sent only to the provider's own address, or to an endpoint
	// given with one.
	Endpoint     string
	Model        string
	Voice        string
	Instructions string
	Functions    []Function
}

// Kinds of event.
const (
	Heard     = "heard"     // what was heard, transcribed (Text)
	Saying    = "saying"    // a piece of the answer's words (Text)
	Said      = "said"      // the answer's words, whole (Text)
	Audio     = "audio"     // a piece of the answer's speech (PCM, Rate)
	Call      = "call"      // the model calls a function (CallID, Name, Args)
	Calls     = "calls"     // the model's calls so far are all made: their results go back, then Continue
	Done      = "done"      // the answer is finished
	Empty     = "empty"     // nothing was heard: there is nothing to answer
	Failed    = "failed"    // the session failed (Err)
	Interrupt = "interrupt" // the answer ended early: the provider's doing, or a Cancel
)

// Event is something from the session.
type Event struct {
	Kind   string
	Text   string
	PCM    []int16
	Rate   int
	CallID string
	Name   string
	Args   string // JSON
	Err    error

	// Expect is a Done's word on waiting for an answer to it, where the server gave one.
	Expect Expect
}

// Expect is what a server says of an answer it has finished: whether the device is to listen for an answer
// to it, and for how long (the app's server, bp_voice in its response.done, docs/app-screen-protocol.md).
type Expect struct {
	// Said is whether the server said anything; without it, the device decides.
	Said bool
	// Reply is whether to listen for an answer.
	Reply bool
	// Listen is how long the person has to start answering; zero for the device's own setting. Always
	// between ListenMin and ListenMax otherwise.
	Listen time.Duration
}

// The bounds a server's listen_seconds is held to.
const (
	ListenMin = 2 * time.Second
	ListenMax = 15 * time.Second
)

// codec is one provider's way of saying things.
type codec interface {
	address(c Config) (string, http.Header, error)
	setup(c Config) []any
	audio(pcm16k []int16) any
	endOfSpeech() []any
	toolResult(callID, name, output string) []any
	// cancel is what stops the answer being made, where the provider has a way to say so.
	cancel() []any
	// goOn is what has the model go on once every call's result is in; nothing where it goes on by itself.
	goOn() []any
	// ready is whether a message says the session is set up, for a provider that says so (Gemini); a
	// provider that does not answers true to its first message, or to none (readyFirst).
	ready(msg []byte) bool
	readyFirst() bool
	read(msg []byte, emit func(Event))
}

// Session is one open session.
type Session struct {
	conn   *websocket.Conn
	codec  codec
	events chan Event

	wmu    sync.Mutex
	closed chan struct{}
	once   sync.Once
}

const (
	// maxMessage is the most one message from a provider may be: a second of speech, encoded, is under
	// a hundred kilobytes. With eventsKept, it bounds what a provider, or a relay posing as one, can make
	// the device hold.
	maxMessage = 1 << 20
	eventsKept = 64
	// writeWithin is how long one message may take to go.
	writeWithin = 10 * time.Second
	// dialWithin is how long the connection may take.
	dialWithin = 15 * time.Second
)

// RefusedError is a provider that would not serve the connection: 401 for a login it does not take, 503
// for a service that is off. As an HTTP status at the handshake, or from the app's server, which takes the
// connection first, as an error and a close code of 4000 and the status.
type RefusedError struct {
	Provider string
	Status   int
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("realtime: %s answered %d %s", e.Provider, e.Status, http.StatusText(e.Status))
}

// ErrNoKey is a provider asked for with no key and no endpoint of its own.
var ErrNoKey = errors.New("realtime: no key")

// Dial opens a session and sends its setup.
func Dial(ctx context.Context, c Config) (*Session, error) {
	cd, err := codecFor(c.Provider)
	if err != nil {
		return nil, err
	}
	addr, header, err := cd.address(c)
	if err != nil {
		return nil, err
	}
	d := websocket.Dialer{HandshakeTimeout: dialWithin, Proxy: nil}
	ctx, cancel := context.WithTimeout(ctx, dialWithin)
	defer cancel()
	conn, resp, err := d.DialContext(ctx, addr, header)
	if err != nil {
		if resp != nil {
			return nil, &RefusedError{Provider: c.Provider, Status: resp.StatusCode}
		}
		return nil, fmt.Errorf("realtime: %s: %w", c.Provider, scrub(err, c.Key))
	}
	conn.SetReadLimit(maxMessage)
	s := &Session{conn: conn, codec: cd, events: make(chan Event, eventsKept), closed: make(chan struct{})}
	setup := cd.setup(c)
	if err := s.write(setup[0]); err != nil {
		_ = conn.Close()
		return nil, err
	}
	// A provider that says when it is set up is waited for before anything else is sent.
	if !cd.readyFirst() {
		_ = conn.SetReadDeadline(time.Now().Add(dialWithin))
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				_ = conn.Close()
				return nil, fmt.Errorf("realtime: %s did not finish setting up: %w", c.Provider, scrub(err, c.Key))
			}
			if cd.ready(msg) {
				break
			}
			var e []Event
			cd.read(msg, func(ev Event) { e = append(e, ev) })
			for _, ev := range e {
				if ev.Kind == Failed {
					_ = conn.Close()
					return nil, ev.Err
				}
			}
		}
		_ = conn.SetReadDeadline(time.Time{})
	}
	for _, m := range setup[1:] {
		if err := s.write(m); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	go s.readLoop()
	return s, nil
}

func codecFor(provider string) (codec, error) {
	switch provider {
	case OpenAI:
		return openAI{base: "wss://api.openai.com/v1/realtime", defaultModel: "gpt-realtime", defaultVoice: "marin", transcribe: "gpt-4o-mini-transcribe"}, nil
	case XAI:
		return openAI{base: "wss://api.x.ai/v1/realtime", defaultModel: "grok-voice", defaultVoice: "Ara"}, nil
	case Gemini:
		return &gemini{heard: new(strings.Builder)}, nil
	case App:
		return openAI{app: true}, nil
	}
	return nil, fmt.Errorf("realtime: not a provider: %q", provider)
}

// endpoint is the address to use: the provider's own, or a relay of the user's own, which has to be a
// secure one (wss://), since the voice and what is said go through it. Insecure lets a test use ws://, and
// the key never goes to such an address.
func endpoint(c Config, own string) (addr string, keyOK bool, err error) {
	if c.Endpoint == "" {
		return own, true, nil
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "wss" && !(Insecure && u.Scheme == "ws")) {
		return "", false, errors.New("realtime: the relay is not a wss:// address")
	}
	return c.Endpoint, u.Scheme == "wss", nil
}

// Insecure lets a relay be a plain ws:// address, for the tests' servers only.
var Insecure = false

// Events is what the session says, until it closes.
func (s *Session) Events() <-chan Event { return s.events }

// Audio sends a piece of the microphone, 16 kHz.
func (s *Session) Audio(pcm16k []int16) error { return s.write(s.codec.audio(pcm16k)) }

// EndOfSpeech says the person has finished, and asks for the answer.
func (s *Session) EndOfSpeech() error {
	for _, m := range s.codec.endOfSpeech() {
		if err := s.write(m); err != nil {
			return err
		}
	}
	return nil
}

// ToolResult answers a function call. The model goes on once Continue is sent, after every call of the
// response that made them is answered.
func (s *Session) ToolResult(callID, name, output string) error {
	for _, m := range s.codec.toolResult(callID, name, output) {
		if err := s.write(m); err != nil {
			return err
		}
	}
	return nil
}

// Cancel asks the provider to stop the answer it is making, ahead of closing: a server that keeps the
// conversation by its connection ends the turn cleanly.
func (s *Session) Cancel() error {
	for _, m := range s.codec.cancel() {
		if err := s.write(m); err != nil {
			return err
		}
	}
	return nil
}

// Continue has the model go on, its calls answered.
func (s *Session) Continue() error {
	for _, m := range s.codec.goOn() {
		if err := s.write(m); err != nil {
			return err
		}
	}
	return nil
}

// Close ends the session at once.
func (s *Session) Close() error {
	var err error
	s.once.Do(func() {
		close(s.closed)
		err = s.conn.Close()
	})
	return err
}

func (s *Session) write(m any) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	select {
	case <-s.closed:
		return errors.New("realtime: closed")
	default:
	}
	_ = s.conn.SetWriteDeadline(time.Now().Add(writeWithin))
	return s.conn.WriteJSON(m)
}

func (s *Session) readLoop() {
	defer close(s.events)
	emit := func(e Event) {
		select {
		case s.events <- e:
		case <-s.closed:
		}
	}
	for {
		_, msg, err := s.conn.ReadMessage()
		if err != nil {
			select {
			case <-s.closed:
			default:
				emit(Event{Kind: Failed, Err: closeReason(err)})
			}
			return
		}
		s.codec.read(msg, emit)
	}
}

// closeReason is why the connection closed: the app's server's refusals, a close code of 4000 and the
// HTTP status, as the refusals at the handshake they stand for; any other as it came.
func closeReason(err error) error {
	var ce *websocket.CloseError
	if errors.As(err, &ce) {
		switch ce.Code {
		case 4000 + http.StatusUnauthorized, 4000 + http.StatusServiceUnavailable:
			return &RefusedError{Provider: App, Status: ce.Code - 4000}
		}
	}
	return err
}

// scrub takes a key out of an error, which can quote the address it was in.
func scrub(err error, key string) error {
	if key == "" || !strings.Contains(err.Error(), key) {
		return err
	}
	return errors.New(strings.ReplaceAll(err.Error(), key, "<key>"))
}

// pcmBase64 is samples as little-endian bytes, in base64.
func pcmBase64(pcm []int16) string {
	b := make([]byte, 2*len(pcm))
	for i, v := range pcm {
		binary.LittleEndian.PutUint16(b[2*i:], uint16(v))
	}
	return base64.StdEncoding.EncodeToString(b)
}

// pcmFrom is base64 little-endian bytes as samples.
func pcmFrom(s string) []int16 {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil
	}
	out := make([]int16, len(b)/2)
	for i := range out {
		out[i] = int16(binary.LittleEndian.Uint16(b[2*i:]))
	}
	return out
}

// upTo24k is 16 kHz speech at 24 kHz, two samples become three, by straight lines between them.
func upTo24k(in []int16) []int16 {
	if len(in) == 0 {
		return nil
	}
	out := make([]int16, 0, len(in)*3/2+1)
	for i := 0; i+1 < len(in); i += 2 {
		a, b := int32(in[i]), int32(in[i+1])
		c := b
		if i+2 < len(in) {
			c = int32(in[i+2])
		}
		out = append(out, int16(a), int16((a+2*b)/3), int16((2*b+c)/3))
	}
	if len(in)%2 == 1 {
		out = append(out, in[len(in)-1])
	}
	return out
}
