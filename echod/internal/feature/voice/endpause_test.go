package voice

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/lib/endpoint"
)

// voiceAt is n tenths of a second of a 300 Hz tone at an RMS level, standing in for a voice.
func voiceAt(tenths int, rms float64) []int16 {
	s := make([]int16, tenths*endpoint.Window)
	for i := range s {
		s[i] = int16(rms * math.Sqrt2 * math.Sin(2*math.Pi*300*float64(i)/16000))
	}
	return s
}

// A second's pause to think ends the turn at the default, and not with End of speech pause at 1.5 seconds;
// the quiet after the sentence still ends it there, at the end of what was said.
func TestEndOfSpeechPauseLetsAPauseGoBy(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	sentence := [][]int16{voiceAt(10, 1500), voiceAt(10, 30), voiceAt(10, 1500)}

	ep := endpoint.New(endpointSettings())
	ended := false
	for _, p := range sentence {
		ended = ep.Feed(p) || ended
	}
	if !ended {
		t.Fatal("at the default 0.6 seconds, a 1 second pause did not end the turn")
	}

	if err := config.Set().Microphone().EndPause(15); err != nil {
		t.Fatal(err)
	}
	ep = endpoint.New(endpointSettings())
	for _, p := range sentence {
		if ep.Feed(p) {
			t.Fatal("at 1.5 seconds, a 1 second pause ended the turn")
		}
	}
	if !ep.Feed(voiceAt(15, 30)) {
		t.Fatal("at 1.5 seconds, 1.5 seconds of quiet after the sentence did not end the turn")
	}
	if got := ep.EndedAt(); got != 30*endpoint.Window {
		t.Errorf("ended at %d samples, want the end of the sentence at %d", got, 30*endpoint.Window)
	}
}

// Two sentences with a second's pause between them are one turn at the defaults (#5 of the app's
// requests), and a short command after the room's quiet still ends after the end of speech pause.
func TestAPauseBetweenSentencesLetsTheSecondIn(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	ep := endpoint.New(endpointSettings())
	for _, p := range [][]int16{voiceAt(5, 20), voiceAt(20, 1500), voiceAt(10, 30), voiceAt(15, 1500)} {
		if ep.Feed(p) {
			t.Fatal("a one-second pause between two sentences ended the turn")
		}
	}
	if !ep.Feed(voiceAt(config.DefaultSentencePause, 30)) {
		t.Fatal("the pause between sentences after the second did not end the turn")
	}

	ep = endpoint.New(endpointSettings())
	ep.Feed(voiceAt(20, 20))
	ep.Feed(voiceAt(4, 1500))
	if !ep.Feed(voiceAt(config.DefaultEndPause, 30)) {
		t.Fatal("a short command after the room's quiet did not end after the end of speech pause")
	}
}
