package appsound

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// What an announcement file may be, as docs/app-screen-protocol.md ("Announcements") has it.
const (
	// format is the only announcement format there is.
	format = 1
	// maxFile bounds the announcement file itself: a few fields.
	maxFile = 64 << 10
	// maxSpeech bounds the speech file: 60 seconds at 24 kHz, 16-bit mono, and room for its header.
	maxSpeech = 3 << 20
	// maxSpeechFor is the longest a spoken message may run.
	maxSpeechFor = 60 * time.Second
)

// The statuses a result file gives.
const (
	statusPlayed  = "played"
	statusDropped = "dropped"
	statusExpired = "expired"
	statusRefused = "refused"
)

// The reasons a result file gives, beside its status (the protocol's table).
const (
	reasonBadJSON       = "bad_json"
	reasonBadFormat     = "bad_format"
	reasonTooLarge      = "too_large"
	reasonSound         = "unknown_sound"
	reasonPriority      = "unknown_priority"
	reasonExpiresAt     = "bad_expires_at"
	reasonSpeechName    = "bad_speech_name"
	reasonNoSpeech      = "no_speech_file"
	reasonBadSpeech     = "bad_speech"
	reasonSpeechLong    = "speech_too_long"
	reasonNothing       = "nothing_to_do"
	reasonQuiet         = "quiet_hours"
	reasonBusy          = "busy"
	reasonQueueFull     = "queue_full"
	reasonInterrupted   = "interrupted"
	reasonNoSpeaker     = "no_speaker"
	reasonPastExpiresAt = "past_expires_at"
	reasonWaited        = "waited_too_long"
)

// The priorities.
const (
	priorityLow    = "low"
	priorityNormal = "normal"
	priorityAlarm  = "alarm"
)

// idPattern is what the name of an announcement may be, before its ".json": the app's own unique name.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// announcementID is the id of the announcement file called name, or false for a name that is not one:
// a result file, the app's file still being written, or an audio file.
func announcementID(name string) (string, bool) {
	id, ok := strings.CutSuffix(name, ".json")
	if !ok || strings.HasSuffix(id, ".result") {
		return "", false
	}
	return id, true
}

// resultName is the result file for the announcement id.
func resultName(id string) string { return id + ".result.json" }

// wire is the announcement file as the app writes it. Fields the daemon does not know are ignored.
type wire struct {
	Format    int    `json:"format"`
	Sound     string `json:"sound"`
	Speech    string `json:"speech"`
	Page      bool   `json:"page"`
	Priority  string `json:"priority"`
	ExpiresAt string `json:"expires_at"`
}

// announcement is one taken in: checked, its speech read.
type announcement struct {
	id       string
	sound    string
	speech   string  // the speech file's name, in the same directory; empty for none
	voice    []int16 // the speech, at speaker.VoiceRate
	page     bool
	priority string
	expires  time.Time // zero for none
}

// refusal is why an announcement is refused, as the result file's reason.
type refusal struct{ reason, detail string }

func (r *refusal) Error() string { return r.reason + ": " + r.detail }

func refuse(reason, format string, a ...any) error {
	return &refusal{reason: reason, detail: fmt.Sprintf(format, a...)}
}

// load reads the announcement id from dir, and its speech, and checks both. The speech file is named in
// a, even when it is refused, so it is deleted with the announcement.
func load(dir, id string) (*announcement, error) {
	a := &announcement{id: id}
	b, err := readSmall(filepath.Join(dir, id+".json"), maxFile)
	if err != nil {
		return a, err
	}
	var w wire
	if err := json.Unmarshal(b, &w); err != nil {
		return a, refuse(reasonBadJSON, "%v", err)
	}
	if w.Speech != "" && safeName(w.Speech) {
		a.speech = w.Speech
	}
	if w.Format != format {
		return a, refuse(reasonBadFormat, "format %d", w.Format)
	}
	if w.Sound != "" {
		if _, ok := sounds[w.Sound]; !ok {
			return a, refuse(reasonSound, "%q", w.Sound)
		}
	}
	a.sound, a.page = w.Sound, w.Page
	switch w.Priority {
	case "", priorityNormal:
		a.priority = priorityNormal
	case priorityLow, priorityAlarm:
		a.priority = w.Priority
	default:
		return a, refuse(reasonPriority, "%q", w.Priority)
	}
	if w.ExpiresAt != "" {
		t, err := time.Parse(time.RFC3339, w.ExpiresAt)
		if err != nil {
			return a, refuse(reasonExpiresAt, "%q", w.ExpiresAt)
		}
		a.expires = t
	}
	if w.Speech != "" {
		if a.speech == "" {
			return a, refuse(reasonSpeechName, "%q", w.Speech)
		}
		voice, err := loadSpeech(filepath.Join(dir, a.speech))
		if err != nil {
			return a, err
		}
		a.voice = voice
	}
	if a.sound == "" && len(a.voice) == 0 && !a.page {
		return a, refuse(reasonNothing, "no sound, speech or page")
	}
	return a, nil
}

// safeName is whether a speech file's name is a plain name in the announcement's own directory, and
// not itself an announcement or a result.
func safeName(name string) bool {
	if name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") || len(name) > 128 {
		return false
	}
	return !strings.HasSuffix(name, ".json")
}

// loadSpeech is the speech file at path at speaker.VoiceRate: WAV, 16-bit PCM, mono, 16 or 24 kHz, at
// most maxSpeechFor.
func loadSpeech(path string) ([]int16, error) {
	b, err := readSmall(path, maxSpeech)
	if err != nil {
		var r *refusal
		if errors.As(err, &r) {
			return nil, refuse(reasonBadSpeech, "%s", r.detail) // over 3 MB, or not a file
		}
		return nil, refuse(reasonNoSpeech, "%v", err)
	}
	samples, f, err := speaker.MonoWAV(b)
	if err != nil {
		return nil, refuse(reasonBadSpeech, "%v", err)
	}
	if f.Channels != 1 || (f.Rate != 16000 && f.Rate != 24000) {
		return nil, refuse(reasonBadSpeech, "%d channels at %d Hz, not mono at 16 or 24 kHz", f.Channels, f.Rate)
	}
	if len(samples) == 0 {
		return nil, refuse(reasonBadSpeech, "no sound in it")
	}
	if time.Duration(len(samples))*time.Second/time.Duration(f.Rate) > maxSpeechFor {
		return nil, refuse(reasonSpeechLong, "%d ms", len(samples)*1000/f.Rate)
	}
	return toVoiceRate(samples, f.Rate), nil
}

// toVoiceRate brings mono speech to speaker.VoiceRate by straight lines between samples, as the
// realtime voice's 24 kHz is brought to it (media.ToVoiceRate): plenty for a voice that is stretched
// again on the way to the card.
func toVoiceRate(in []int16, rate int) []int16 {
	if rate == speaker.VoiceRate || len(in) < 2 {
		return in
	}
	n := int(int64(len(in)) * int64(speaker.VoiceRate) / int64(rate))
	out := make([]int16, n)
	step := float64(rate) / float64(speaker.VoiceRate)
	for i := range out {
		pos := float64(i) * step
		j := int(pos)
		if j >= len(in)-1 {
			out[i] = in[len(in)-1]
			continue
		}
		frac := pos - float64(j)
		out[i] = int16(float64(in[j])*(1-frac) + float64(in[j+1])*frac)
	}
	return out
}

// readSmall reads the regular file at path, refusing one larger than most without reading it all:
// what is checked is what was opened, so a file swapped for a pipe on the way does not hang the reader.
func readSmall(path string, most int64) ([]byte, error) {
	fh, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer fh.Close()
	fi, err := fh.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, refuse(reasonTooLarge, "%s is not a file", filepath.Base(path))
	}
	if fi.Size() > most {
		return nil, refuse(reasonTooLarge, "%s is %d bytes, at most %d", filepath.Base(path), fi.Size(), most)
	}
	b, err := io.ReadAll(io.LimitReader(fh, most+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > most {
		return nil, refuse(reasonTooLarge, "%s is more than %d bytes", filepath.Base(path), most)
	}
	return b, nil
}
