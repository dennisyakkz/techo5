package appsound

import (
	"github.com/HuskerMinion/techo5/echod/internal/feature/notify"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// done is the rising pair an app's done plays: the reminder's falling notes turned the other way.
var done = []speaker.Note{{Freq: 784, Ms: 120}, {Freq: 0, Ms: 50}, {Freq: 1175, Ms: 240}}

// sounds are the device's own sounds an announcement may name, as the device plays them now: an own
// sound chosen on the setup page plays in the stock one's place.
var sounds = map[string]func() []speaker.Note{
	"attention": speaker.AnnounceSound,
	"reminder":  notify.Tone,
	"done":      func() []speaker.Note { return done },
	"timer":     speaker.TimerSound,
}
