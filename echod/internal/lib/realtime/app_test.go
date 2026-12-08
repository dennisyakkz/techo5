package realtime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// The app's server is the app's address with the app's token, and is asked for no model.
func TestTheAppsServerIsAddressedWithTheAppsLogin(t *testing.T) {
	o := openAI{app: true}
	addr, h, err := o.address(Config{Provider: App, Endpoint: "wss://planner.example/api/voice/realtime", Key: "tok-123"})
	if err != nil || addr != "wss://planner.example/api/voice/realtime" || h.Get("Authorization") != "Bearer tok-123" {
		t.Errorf("address %q, header %v, err %v", addr, h, err)
	}
	if _, _, err := o.address(Config{Provider: App, Key: "tok-123"}); err == nil {
		t.Error("addressed with no address from the app")
	}
	if _, _, err := o.address(Config{Provider: App, Endpoint: "https://planner.example/", Key: "tok-123"}); err == nil {
		t.Error("addressed at an address that is not wss://")
	}
}

// A session with the app's server names no voice and asks for no transcription: both are the server's.
// Cancelled, it asks the server to stop its answer, which ends as one cut off.
func TestASessionWithTheAppsServer(t *testing.T) {
	f := &fakeServer{}
	f.script = func(m map[string]any) []string {
		if m["type"] == "response.cancel" {
			return []string{`{"type":"response.done","response":{"status":"cancelled"}}`}
		}
		return nil
	}
	s, err := Dial(context.Background(), Config{Provider: App, Endpoint: f.start(t), Key: "tok-123", Instructions: "device facts"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_ = s.EndOfSpeech()
	if err := s.Cancel(); err != nil {
		t.Fatal(err)
	}
	if evs := collect(t, s, Interrupt); kinds(evs) != Interrupt {
		t.Errorf("events %s", kinds(evs))
	}
	got := f.sent()
	session, _ := got[0]["session"].(map[string]any)
	audio, _ := session["audio"].(map[string]any)
	in, _ := audio["input"].(map[string]any)
	out, _ := audio["output"].(map[string]any)
	if _, ok := out["voice"]; ok {
		t.Errorf("a voice was named: %v", out)
	}
	if _, ok := in["transcription"]; ok {
		t.Errorf("a transcription was asked for: %v", in)
	}
	if session["instructions"] != "device facts" {
		t.Errorf("instructions %v", session["instructions"])
	}
	if strings.Contains(f.query, "model=") {
		t.Errorf("a model was asked for: %q", f.query)
	}
	if got[len(got)-1]["type"] != "response.cancel" {
		t.Errorf("last sent %v", got[len(got)-1])
	}
}

// A server that will not take the connection says why, by its status.
func TestARefusedConnectionSaysItsStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no", http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := Dial(context.Background(), Config{Provider: App, Endpoint: "ws" + strings.TrimPrefix(srv.URL, "http"), Key: "tok-123"})
	var refused *RefusedError
	if !errors.As(err, &refused) || refused.Status != http.StatusUnauthorized || strings.Contains(err.Error(), "tok-123") {
		t.Errorf("err %v", err)
	}
}

// The app's server takes the connection and then refuses it: an error saying why and a close code of
// 4401 or 4503, either read as the refusal it stands for. A turn with no audio is nothing heard.
func TestTheAppsServerRefusesAfterTakingTheConnection(t *testing.T) {
	for _, c := range []struct {
		code  string
		close int
		want  int
	}{{"invalid_token", 4401, http.StatusUnauthorized}, {"voice_unavailable", 4503, http.StatusServiceUnavailable}} {
		for _, withError := range []bool{true, false} {
			up := websocket.Upgrader{}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				conn, err := up.Upgrade(w, r, nil)
				if err != nil {
					return
				}
				defer conn.Close()
				if withError {
					_ = conn.WriteMessage(websocket.TextMessage, []byte(`{"type":"error","error":{"code":"`+c.code+`","message":"no"}}`))
				}
				_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(c.close, "no"))
				time.Sleep(100 * time.Millisecond)
			}))
			s, err := Dial(context.Background(), Config{Provider: App, Endpoint: "ws" + strings.TrimPrefix(srv.URL, "http"), Key: "tok-123"})
			if err != nil {
				srv.Close()
				t.Fatal(err)
			}
			evs := collect(t, s, Failed)
			var refused *RefusedError
			if e := evs[len(evs)-1]; !errors.As(e.Err, &refused) || refused.Status != c.want {
				t.Errorf("%s (error event %v): %v", c.code, withError, e.Err)
			}
			s.Close()
			srv.Close()
		}
	}

	var got []Event
	openAI{app: true}.read([]byte(`{"type":"error","error":{"code":"no_audio","message":"nothing"}}`), func(e Event) { got = append(got, e) })
	if kinds(got) != Empty {
		t.Errorf("no_audio is %s", kinds(got))
	}
}
