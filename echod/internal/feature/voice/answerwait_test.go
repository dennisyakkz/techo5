package voice

import (
	"testing"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/feature/wakeword"
	"github.com/HuskerMinion/techo5/echod/internal/lib/realtime"
)

func TestHowLongAnAnswerIsWaitedFor(t *testing.T) {
	const own = 4
	server := func(reply bool, listen time.Duration) realtime.Expect {
		return realtime.Expect{Said: true, Reply: reply, Listen: listen}
	}
	for _, c := range []struct {
		name    string
		x       realtime.Expect
		said    string
		seconds int
		want    time.Duration
	}{
		{"a question", realtime.Expect{}, "Shall I put it on the list?", own, own * time.Second},
		{"a quoted question", realtime.Expect{}, `He asked: "is it ready?" `, own, own * time.Second},
		{"a full-width question", realtime.Expect{}, "要加到清单吗？", own, own * time.Second},
		{"no question", realtime.Expect{}, "It is on the list.", own, 0},
		{"a question in the middle", realtime.Expect{}, "Ready? It is on the list.", own, 0},
		{"the server waits", server(true, 0), "It is on the list.", own, own * time.Second},
		{"the server waits its own time", server(true, 7*time.Second), "Which day?", own, 7 * time.Second},
		{"the server does not wait", server(false, 0), "Nice, isn't it?", own, 0},
		{"off on the device", realtime.Expect{}, "Which day?", 0, 0},
		{"off on the device, the server asking", server(true, 7*time.Second), "Which day?", 0, 0},
	} {
		if got := answerWait(c.x, c.said, c.seconds); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// An answer the server says waits for nothing is not listened for, question mark or not; nor is one that
// was stopped.
func TestARealtimeAnswerThatWaitsForNothing(t *testing.T) {
	for name, last := range map[string]realtime.Event{
		"the server's no": {Kind: realtime.Done, Expect: realtime.Expect{Said: true}},
		"stopped":         {Kind: realtime.Interrupt},
	} {
		g := newRTRig(t)
		_ = g.r.Start("")
		s := g.waitDial(t)
		s.events <- realtime.Event{Kind: realtime.Audio, PCM: []int16{1, 2, 3, 4}, Rate: 24000}
		s.events <- realtime.Event{Kind: realtime.Said, Text: "Anything else?"}
		s.events <- last
		for _, e := range g.waitPosted(t, evRunEnd) {
			if e.kind == evAnswerAsked {
				t.Errorf("%s: an answer was waited for", name)
			}
		}
		_ = g.r.Stop()
		g.r.counting.Wait()
	}
}

// The follow-up an answer asked for has the answer's time to be started in, not the slot's.
func TestTheAskedForFollowUpHasItsOwnTime(t *testing.T) {
	c := &conversation{}
	n := nextTurn{followUp: true, listen: 6 * time.Second}
	if got := c.listenFor(n); got != 6*time.Second {
		t.Fatalf("listens %v, want 6s", got)
	}
	n.listen = 0
	if got := c.listenFor(n); got != wakeword.MaxListen(0) && got != wakeword.FollowUp(0) {
		t.Fatalf("listens %v without a time of its own", got)
	}
}

// An answer that asked something owes a follow-up in the same session, with the answer's time; from any
// other assistant, the event is not its, and nothing is owed.
func TestAnAskingRealtimeAnswerOwesAFollowUp(t *testing.T) {
	c := &conversation{realtime: newRealtime(func(event) {}), direct: newDirect(func(event) {})}
	c.be, c.phase, c.slot = c.realtime, phaseReplying, 1
	c.turnEvent(event{kind: evAnswerAsked, listen: 5 * time.Second})
	if p := c.pending; p == nil || !p.followUp || !p.rtResume || p.slot != 1 || p.listen != 5*time.Second {
		t.Fatalf("owes %+v", p)
	}

	c.pending, c.be = nil, c.direct
	c.turnEvent(event{kind: evAnswerAsked, listen: 5 * time.Second})
	if c.pending != nil {
		t.Fatalf("another assistant owes %+v", c.pending)
	}
}
