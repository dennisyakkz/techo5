package realtime

import (
	"testing"
	"time"
)

func TestAServerSaysWhetherItWaitsForAnAnswer(t *testing.T) {
	done := func(extra string) Event {
		var got []Event
		openAI{}.read([]byte(`{"type":"response.done","response":{"status":"completed","output":[{"type":"message"}]}`+extra+`}`),
			func(e Event) { got = append(got, e) })
		if len(got) != 1 || got[0].Kind != Done {
			t.Fatalf("%s: got %+v, want one Done", extra, got)
		}
		return got[0]
	}
	for _, c := range []struct {
		extra string
		want  Expect
	}{
		{``, Expect{}},
		{`,"bp_voice":{}`, Expect{}},
		{`,"bp_voice":{"expect_reply":true}`, Expect{Said: true, Reply: true}},
		{`,"bp_voice":{"expect_reply":false,"listen_seconds":5}`, Expect{Said: true, Listen: 5 * time.Second}},
		{`,"bp_voice":{"expect_reply":true,"listen_seconds":4.5}`, Expect{Said: true, Reply: true, Listen: 4500 * time.Millisecond}},
		{`,"bp_voice":{"expect_reply":true,"listen_seconds":0}`, Expect{Said: true, Reply: true, Listen: ListenMin}},
		{`,"bp_voice":{"expect_reply":true,"listen_seconds":1e300}`, Expect{Said: true, Reply: true, Listen: ListenMax}},
		{`,"bp_voice":{"expect_reply":true,"later":"x"}`, Expect{Said: true, Reply: true}},
	} {
		if got := done(c.extra).Expect; got != c.want {
			t.Errorf("%s: %+v, want %+v", c.extra, got, c.want)
		}
	}
}

func TestACallingResponseSaysNothingOfWaiting(t *testing.T) {
	var got []Event
	openAI{}.read([]byte(`{"type":"response.done","response":{"status":"completed","output":[{"type":"function_call"}]},"bp_voice":{"expect_reply":true}}`),
		func(e Event) { got = append(got, e) })
	if len(got) != 1 || got[0].Kind != Calls || got[0].Expect != (Expect{}) {
		t.Fatalf("got %+v, want one Calls with no Expect", got)
	}
}
