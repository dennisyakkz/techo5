//go:build !dot && !spot && !panel

package appsound

import (
	"context"
	"sync"
	"time"

	"github.com/HuskerMinion/techo5/echod/internal/config"
	"github.com/HuskerMinion/techo5/echod/internal/feature/app"
	"github.com/HuskerMinion/techo5/echod/internal/feature/dashboard"
	"github.com/HuskerMinion/techo5/echod/internal/feature/notify"
	"github.com/HuskerMinion/techo5/echod/internal/feature/voice"
	"github.com/HuskerMinion/techo5/echod/internal/hardware/speaker"
)

// Level and gaps of what plays.
const (
	// chimeLevel is how loud a sound is drawn, as a notification's chime is.
	chimeLevel = 0.5
	// gap is between the sound and the speech, so the two are heard as one event and not a chord.
	gap = 400 * time.Millisecond
	// tail is left after the last of it for the card to play out.
	tail = 300 * time.Millisecond
)

var (
	once     sync.Once
	instance *Feature
)

// Get returns the feature, wired to the device.
func Get() *Feature {
	once.Do(func() {
		instance = &Feature{
			Dir:      app.Device.Announce(),
			now:      time.Now,
			quiet:    config.Quiet,
			turn:     func() bool { return voice.Get().Busy() },
			held:     func() bool { return speaker.Sound().Busy() },
			pageHere: func() bool { return dashboard.Get().Mode() == config.DashboardApp && Page.Listeners() > 0 },
			showPage: func() { Page.Emit(struct{}{}) },
			play:     playOut,
			sleep:    sleep,
		}
	})
	return instance
}

// sleep waits d, and reports false when ctx ends first.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// playOut plays a's sound and speech on the speaker, in the bell's own lane, at the device's volume or a
// notification's floor. It waits its turn behind what holds the speaker for up to within, and stops
// when a turn starts while it plays.
func playOut(ctx context.Context, a *announcement, within time.Duration) playOutcome {
	var notes []speaker.Note
	if a.sound != "" {
		notes = sounds[a.sound]()
	}
	began, cut := false, false
	claim := speaker.Sound().ClaimTurn("app announcement", within, func(cctx context.Context, pl *speaker.Player) error {
		began = true
		step := max(pl.Step(), notify.ChimeFloor)
		var left time.Duration
		if len(notes) > 0 {
			pl.Bell(step, chimeLevel, notes...)
			left = speaker.Length(notes)
		}
		if len(a.voice) > 0 {
			if len(notes) > 0 && !waitOut(ctx, cctx, left+gap) {
				pl.DropBell()
				cut = true
				return nil
			}
			pl.BellVoice(step, a.voice)
			left = time.Duration(len(a.voice)) * time.Second / speaker.VoiceRate
		}
		if !waitOut(ctx, cctx, left+tail) {
			pl.DropBell()
			cut = true
		}
		return nil
	})
	<-claim.Done()
	switch {
	case claim.Err() != nil:
		return outcomeNoSpeaker
	case !began:
		return outcomeNeverBegan
	case cut || claim.Stopped():
		return outcomeInterrupted
	}
	return outcomePlayed
}

// waitOut waits d while the sound plays, and reports false when it is cut short: the daemon stops, the
// claim is taken away, or the assistant starts a turn (a wake word heard over it).
func waitOut(ctx, cctx context.Context, d time.Duration) bool {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if voice.Get().Busy() {
			return false
		}
		step := min(time.Until(end), 100*time.Millisecond)
		select {
		case <-ctx.Done():
			return false
		case <-cctx.Done():
			return false
		case <-time.After(step):
		}
	}
	return true
}
