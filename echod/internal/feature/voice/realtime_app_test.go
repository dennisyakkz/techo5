package voice

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/appauth"
	"github.com/HuskerMinion/techo5/echod/internal/lib/llm"
	"github.com/HuskerMinion/techo5/echod/internal/lib/realtime"
)

// calendarGate is the lockout with the device's agenda tool among its tools, as the assistant's has.
type calendarGate struct{ fakeGate }

func (g *calendarGate) Tools() []llm.Tool {
	return append(g.fakeGate.Tools(), llm.Tool{Name: "calendar", Description: "the agenda"})
}

// appRig is the realtime rig answered by the app's server, with the login the app has given.
func appRig(t *testing.T, login *appauth.Service) (*rtRig, *calendarGate, chan realtime.Config) {
	t.Helper()
	g := newRTRig(t)
	if err := config.Set().Realtime().Set(config.RealtimeApp, "wss://relay.example", "m", "v", 0); err != nil {
		t.Fatal(err)
	}
	gate := &calendarGate{}
	was := newGate
	newGate = func() ToolGate { return gate }
	wasVoice := appVoice
	appVoice = func() (*appauth.Service, error) {
		if login == nil {
			return nil, errNoAppVoice
		}
		return login, nil
	}
	t.Cleanup(func() { newGate, appVoice = was, wasVoice })
	dialed := make(chan realtime.Config, 8)
	g.r.dial = func(ctx context.Context, c realtime.Config) (rtSession, error) {
		s := newFakeSession()
		g.mu.Lock()
		g.sess = append(g.sess, s)
		g.mu.Unlock()
		dialed <- c
		g.dialed <- struct{}{}
		return s, nil
	}
	return g, gate, dialed
}

func names(fns []realtime.Function) []string {
	var out []string
	for _, f := range fns {
		out = append(out, f.Name)
	}
	return out
}

// The app's server is ready only with a login from the app that is good now, whatever the day's minutes;
// it is dialed at the app's address with the app's token, names no model or voice, is told about the
// device only, and gets the device's tools under device_, less the agenda, which is the app's own.
func TestTheAppsServerAnswersWithTheAppsLogin(t *testing.T) {
	login := &appauth.Service{URL: "wss://planner.example/api/voice/realtime", Token: "tok-123", ExpiresAt: time.Now().Add(time.Hour)}
	g, gate, dialed := appRig(t, login)
	wasInstr := instructions
	instructions = func(fromApp bool) string {
		if fromApp {
			return "device facts"
		}
		return "persona"
	}
	t.Cleanup(func() { instructions = wasInstr })

	// The minutes of the day are the providers' that bill by them: used up, the app's server still answers.
	_ = config.Set().Realtime().Used(config.MaxDailyMinutes*60, time.Now())
	if !g.r.Ready() {
		t.Fatal("not ready with a good login")
	}
	if rc := config.Get().Realtime; rc.Endpoint != "" || rc.Model != "" || rc.Voice != "" || rc.Key != "" {
		t.Errorf("the app's server kept an address, a model, a voice or a key of its own: %+v", rc)
	}
	login.ExpiresAt = time.Now().Add(10 * time.Second)
	if g.r.Ready() {
		t.Error("ready with a login about to expire")
	}
	login.ExpiresAt = time.Now().Add(time.Hour)

	_ = g.r.Start("")
	s := g.waitDial(t)
	c := <-dialed
	if c.Provider != realtime.App || c.Endpoint != login.URL || c.Key != login.Token || c.Model != "" || c.Voice != "" || c.Instructions != "device facts" {
		t.Errorf("dialed %+v", c)
	}
	want := []string{"device_set_timer", "device_web_search", "HassTurnOn", "GetLiveContext", "calendar_get_events"}
	if got := names(c.Functions); !slices.Equal(got, want) {
		t.Errorf("offered %v, want %v", got, want)
	}

	// A device tool is called by its name under device_, and only so; Home Assistant's by its own.
	waitUntilT(t, func() bool { g.r.mu.Lock(); defer g.r.mu.Unlock(); return g.r.turn != nil })
	tr := g.r.turn
	if out := g.r.call(tr, "device_set_timer", "{}"); out != "ran set_timer" {
		t.Errorf("device_set_timer: %q", out)
	}
	if out := g.r.call(tr, "set_timer", "{}"); !strings.HasPrefix(out, "error:") {
		t.Errorf("set_timer, unprefixed, ran: %q", out)
	}
	if out := g.r.call(tr, "HassTurnOn", "{}"); out != "done HassTurnOn" {
		t.Errorf("HassTurnOn: %q", out)
	}
	if !slices.Equal(gate.ran, []string{"set_timer"}) {
		t.Errorf("ran %v", gate.ran)
	}

	// Stopped while it answers, the answer is cancelled before the connection closes; stopped once it has
	// answered, there is nothing to cancel.
	_ = g.r.End()
	_ = g.r.Stop()
	s.mu.Lock()
	cancels, closed := s.cancels, s.closed
	s.mu.Unlock()
	if cancels != 1 || !closed {
		t.Errorf("stopped while answering: %d cancels, closed %v", cancels, closed)
	}
	_ = g.r.Start("")
	s2 := g.waitDial(t)
	<-dialed
	_ = g.r.End()
	waitUntilT(t, func() bool { s2.mu.Lock(); defer s2.mu.Unlock(); return s2.ended == 1 })
	s2.events <- realtime.Event{Kind: realtime.Said, Text: "Klaar."}
	s2.events <- realtime.Event{Kind: realtime.Done}
	g.waitPosted(t, evRunEnd)
	_ = g.r.Stop()
	s2.mu.Lock()
	defer s2.mu.Unlock()
	if s2.cancels != 0 {
		t.Errorf("a finished answer was cancelled")
	}
}

// With no login from the app, the app's server is not ready, and a turn that starts all the same fails
// as a session that could not be opened does, dialing nothing.
func TestTheAppsServerWithNoLoginFails(t *testing.T) {
	g, _, _ := appRig(t, nil)
	if g.r.Ready() {
		t.Fatal("ready with no login")
	}
	_ = g.r.Start("")
	evs := g.waitPosted(t, evError)
	if e := evs[len(evs)-1]; e.code != "realtime-failed" || !strings.Contains(e.msg, "no login") {
		t.Errorf("posted %+v", e)
	}
	select {
	case <-g.dialed:
		t.Error("dialed with no login")
	default:
	}
}
