package appsound

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fake is a Feature with no device: what it would play is recorded.
type fake struct {
	*Feature
	clock   time.Time
	played  []*announcement
	pages   int
	outcome playOutcome
	quietOn bool
	turnOn  int // how many looks the assistant stays busy for
	heldOn  bool
	appPage bool
}

func newFake(t *testing.T) *fake {
	t.Helper()
	fk := &fake{clock: time.Date(2026, 12, 22, 7, 30, 0, 0, time.UTC), appPage: true}
	fk.Feature = &Feature{
		Dir:      t.TempDir(),
		now:      func() time.Time { return fk.clock },
		quiet:    func() bool { return fk.quietOn },
		turn:     func() bool { b := fk.turnOn > 0; fk.turnOn = max(0, fk.turnOn-1); return b },
		held:     func() bool { return fk.heldOn },
		pageHere: func() bool { return fk.appPage },
		showPage: func() { fk.pages++ },
		play: func(_ context.Context, a *announcement, _ time.Duration) playOutcome {
			fk.played = append(fk.played, a)
			return fk.outcome
		},
		sleep: func(_ context.Context, d time.Duration) bool { fk.clock = fk.clock.Add(d); return true },
	}
	return fk
}

// put writes an announcement as the app does, with its modification time t after the start.
func (fk *fake) put(t *testing.T, id string, v map[string]any, after time.Duration) {
	t.Helper()
	b, _ := json.Marshal(v)
	p := filepath.Join(fk.Dir, id+".json")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	mt := time.Date(2026, 12, 22, 7, 0, 0, 0, time.UTC).Add(after)
	_ = os.Chtimes(p, mt, mt)
}

// wav writes a WAV file of n samples at rate, channels channels.
func (fk *fake) wav(t *testing.T, name string, rate, channels, n int) {
	t.Helper()
	data := make([]byte, n*2*channels)
	for i := 0; i < n*channels; i++ {
		binary.LittleEndian.PutUint16(data[2*i:], uint16(int16(i%200-100)))
	}
	h := make([]byte, 44)
	copy(h, "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(36+len(data)))
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1)
	binary.LittleEndian.PutUint16(h[22:], uint16(channels))
	binary.LittleEndian.PutUint32(h[24:], uint32(rate))
	binary.LittleEndian.PutUint32(h[28:], uint32(rate*2*channels))
	binary.LittleEndian.PutUint16(h[32:], uint16(2*channels))
	binary.LittleEndian.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(len(data)))
	if err := os.WriteFile(filepath.Join(fk.Dir, name), append(h, data...), 0o600); err != nil {
		t.Fatal(err)
	}
}

// result reads the result file for id.
func (fk *fake) result(t *testing.T, id string) result {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fk.Dir, resultName(id)))
	if err != nil {
		t.Fatalf("no result for %s: %v", id, err)
	}
	var r result
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return r
}

func (fk *fake) gone(t *testing.T, names ...string) {
	t.Helper()
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(fk.Dir, n)); err == nil {
			t.Errorf("%s still there", n)
		}
	}
}

func (fk *fake) drain(t *testing.T) {
	t.Helper()
	for i := 0; i < 50 && fk.once(context.Background()); i++ {
	}
}

func want(t *testing.T, r result, status, reason string, page bool) {
	t.Helper()
	if r.Status != status || r.Reason != reason || r.Page != page || r.Format != 1 {
		t.Errorf("result %+v, want %s %q page %v", r, status, reason, page)
	}
}

func TestASoundAndSpeechPlayAndAreDeleted(t *testing.T) {
	fk := newFake(t)
	fk.wav(t, "speech-1.wav", 24000, 1, 24000) // a second
	fk.put(t, "r1", map[string]any{"format": 1, "sound": "reminder", "speech": "speech-1.wav", "page": true, "extra": "ignored"}, 0)
	fk.drain(t)
	if len(fk.played) != 1 {
		t.Fatalf("played %d", len(fk.played))
	}
	a := fk.played[0]
	if a.sound != "reminder" || a.priority != priorityNormal || len(a.voice) < 15900 || len(a.voice) > 16100 {
		t.Errorf("played %q %s with %d samples, want reminder, normal, a second at 16 kHz", a.sound, a.priority, len(a.voice))
	}
	if fk.pages != 1 {
		t.Errorf("page up %d times", fk.pages)
	}
	want(t, fk.result(t, "r1"), statusPlayed, "", true)
	fk.gone(t, "r1.json", "speech-1.wav")
}

func TestOldestFirst(t *testing.T) {
	fk := newFake(t)
	fk.put(t, "b", map[string]any{"format": 1, "sound": "done"}, 2*time.Second)
	fk.put(t, "a", map[string]any{"format": 1, "sound": "attention"}, time.Second)
	fk.put(t, "c", map[string]any{"format": 1, "sound": "timer"}, 3*time.Second)
	fk.drain(t)
	var got []string
	for _, a := range fk.played {
		got = append(got, a.id)
	}
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Errorf("order %v", got)
	}
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		v      map[string]any
		reason string
	}{
		{"format", map[string]any{"format": 2, "sound": "done"}, reasonBadFormat},
		{"sound", map[string]any{"format": 1, "sound": "trumpet"}, reasonSound},
		{"priority", map[string]any{"format": 1, "sound": "done", "priority": "urgent"}, reasonPriority},
		{"expires", map[string]any{"format": 1, "sound": "done", "expires_at": "tomorrow"}, reasonExpiresAt},
		{"nothing", map[string]any{"format": 1}, reasonNothing},
		{"missing speech", map[string]any{"format": 1, "speech": "nope.wav"}, reasonNoSpeech},
		{"speech path", map[string]any{"format": 1, "speech": "../etc/passwd"}, reasonSpeechName},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fk := newFake(t)
			fk.put(t, "x", tc.v, 0)
			fk.drain(t)
			if len(fk.played) != 0 {
				t.Error("played a refused announcement")
			}
			want(t, fk.result(t, "x"), statusRefused, tc.reason, false)
			fk.gone(t, "x.json")
		})
	}
}

func TestSpeechIsChecked(t *testing.T) {
	for _, tc := range []struct {
		name            string
		rate, ch, n     int
		reason          string
		wantPlayedCount int
	}{
		{"16 kHz", 16000, 1, 1600, "", 1},
		{"stereo", 16000, 2, 1600, reasonBadSpeech, 0},
		{"44.1 kHz", 44100, 1, 4410, reasonBadSpeech, 0},
		{"too long", 16000, 1, 16000*60 + 16, reasonSpeechLong, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fk := newFake(t)
			fk.wav(t, "s.wav", tc.rate, tc.ch, tc.n)
			fk.put(t, "x", map[string]any{"format": 1, "speech": "s.wav"}, 0)
			fk.drain(t)
			if len(fk.played) != tc.wantPlayedCount {
				t.Fatalf("played %d", len(fk.played))
			}
			r := fk.result(t, "x")
			if tc.reason == "" {
				want(t, r, statusPlayed, "", false)
			} else {
				want(t, r, statusRefused, tc.reason, false)
			}
			fk.gone(t, "x.json", "s.wav")
		})
	}
}

func TestQuietHours(t *testing.T) {
	fk := newFake(t)
	fk.quietOn = true
	fk.put(t, "n", map[string]any{"format": 1, "sound": "reminder", "page": true}, time.Second)
	fk.put(t, "l", map[string]any{"format": 1, "sound": "reminder", "page": true, "priority": "low"}, 2*time.Second)
	fk.put(t, "a", map[string]any{"format": 1, "sound": "reminder", "priority": "alarm"}, 3*time.Second)
	fk.put(t, "p", map[string]any{"format": 1, "page": true}, 4*time.Second)
	fk.drain(t)
	want(t, fk.result(t, "n"), statusDropped, reasonQuiet, true)
	want(t, fk.result(t, "l"), statusDropped, reasonQuiet, false)
	want(t, fk.result(t, "a"), statusPlayed, "", false)
	want(t, fk.result(t, "p"), statusPlayed, "", true)
	if len(fk.played) != 1 || fk.played[0].id != "a" {
		t.Errorf("played %v, want only the alarm", fk.played)
	}
	if fk.pages != 2 {
		t.Errorf("page up %d times, want 2 (normal and page only)", fk.pages)
	}
}

func TestLowIsDroppedWhileBusy(t *testing.T) {
	fk := newFake(t)
	fk.heldOn = true
	fk.put(t, "l", map[string]any{"format": 1, "sound": "done", "priority": "low"}, 0)
	fk.drain(t)
	want(t, fk.result(t, "l"), statusDropped, reasonBusy, false)
}

func TestNormalWaitsForTheAssistant(t *testing.T) {
	fk := newFake(t)
	fk.turnOn = 5
	fk.put(t, "n", map[string]any{"format": 1, "sound": "done"}, 0)
	fk.drain(t)
	want(t, fk.result(t, "n"), statusPlayed, "", false)
	if len(fk.played) != 1 {
		t.Errorf("played %d", len(fk.played))
	}
}

func TestExpiry(t *testing.T) {
	fk := newFake(t)
	fk.put(t, "late", map[string]any{"format": 1, "sound": "done", "expires_at": fk.clock.Add(-time.Minute).Format(time.RFC3339)}, 0)
	fk.drain(t)
	want(t, fk.result(t, "late"), statusExpired, reasonPastExpiresAt, false)

	// One that runs out while the assistant talks.
	fk.turnOn = 1000
	fk.put(t, "wait", map[string]any{"format": 1, "sound": "done", "expires_at": fk.clock.Add(time.Second).Format(time.RFC3339)}, 0)
	fk.drain(t)
	want(t, fk.result(t, "wait"), statusExpired, reasonPastExpiresAt, false)

	// One with no expires_at gives up after maxWait.
	fk.turnOn = 1 << 30
	fk.put(t, "long", map[string]any{"format": 1, "sound": "done"}, 0)
	fk.drain(t)
	want(t, fk.result(t, "long"), statusExpired, reasonWaited, false)
	if len(fk.played) != 0 {
		t.Errorf("played %d", len(fk.played))
	}
}

func TestOutcomes(t *testing.T) {
	for _, tc := range []struct {
		o              playOutcome
		status, reason string
	}{
		{outcomeNeverBegan, statusExpired, reasonWaited},
		{outcomeInterrupted, statusDropped, reasonInterrupted},
		{outcomeNoSpeaker, statusDropped, reasonNoSpeaker},
	} {
		fk := newFake(t)
		fk.outcome = tc.o
		fk.put(t, "x", map[string]any{"format": 1, "sound": "done"}, 0)
		fk.drain(t)
		want(t, fk.result(t, "x"), tc.status, tc.reason, false)
	}
}

func TestQueueFull(t *testing.T) {
	fk := newFake(t)
	for i := range 12 {
		fk.put(t, string(rune('a'+i)), map[string]any{"format": 1, "sound": "done"}, time.Duration(i)*time.Second)
	}
	fk.once(context.Background())
	want(t, fk.result(t, "k"), statusDropped, reasonQueueFull, false)
	want(t, fk.result(t, "l"), statusDropped, reasonQueueFull, false)
	want(t, fk.result(t, "a"), statusPlayed, "", false)
	fk.drain(t)
	if len(fk.played) != 10 {
		t.Errorf("played %d, want 10", len(fk.played))
	}
}

func TestNoAppPage(t *testing.T) {
	fk := newFake(t)
	fk.appPage = false
	fk.put(t, "x", map[string]any{"format": 1, "sound": "done", "page": true}, 0)
	fk.drain(t)
	want(t, fk.result(t, "x"), statusPlayed, "", false)
	if fk.pages != 0 {
		t.Error("page brought up where the Dashboard is not the app's")
	}
}

func TestNamesThatAreNoAnnouncement(t *testing.T) {
	fk := newFake(t)
	_ = os.WriteFile(filepath.Join(fk.Dir, "x.json.part"), []byte("{"), 0o600)    // still being written
	_ = os.WriteFile(filepath.Join(fk.Dir, "bad name.json"), []byte("{}"), 0o600) // no id
	_ = os.WriteFile(filepath.Join(fk.Dir, "old.result.json"), []byte("{}"), 0o600)
	fk.drain(t)
	if _, err := os.Stat(filepath.Join(fk.Dir, "x.json.part")); err != nil {
		t.Error("a file being written was taken")
	}
	if _, err := os.Stat(filepath.Join(fk.Dir, "old.result.json")); err != nil {
		t.Error("a fresh result file was deleted")
	}
	fk.gone(t, "bad name.json")
	if len(fk.played) != 0 {
		t.Error("played something")
	}
}

func TestTidy(t *testing.T) {
	fk := newFake(t)
	old := fk.clock.Add(-2 * time.Hour)
	ancient := fk.clock.Add(-25 * time.Hour)
	for name, mt := range map[string]time.Time{"stray.wav": old, "fresh.wav": fk.clock, "old.result.json": ancient, "recent.result.json": old, "named.wav": old} {
		p := filepath.Join(fk.Dir, name)
		_ = os.WriteFile(p, []byte("x"), 0o600)
		_ = os.Chtimes(p, mt, mt)
	}
	// An announcement still waiting names named.wav: it stays however old.
	fk.put(t, "w", map[string]any{"format": 1, "speech": "named.wav"}, 0)
	fk.tidy()
	fk.gone(t, "stray.wav", "old.result.json")
	for _, n := range []string{"fresh.wav", "recent.result.json", "named.wav", "w.json"} {
		if _, err := os.Stat(filepath.Join(fk.Dir, n)); err != nil {
			t.Errorf("%s deleted", n)
		}
	}
}
