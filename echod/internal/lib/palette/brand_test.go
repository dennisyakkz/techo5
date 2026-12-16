package palette

import "testing"

// Every pair a Brand theme draws reads: words at 4.5:1 or better on whatever they are drawn on, and what
// shows a control or its state at 3:1 against what is next to it (buddyplan-techo5-requests#7).
func TestBrandsRead(t *testing.T) {
	for name, b := range Brands {
		p := Named(name)
		if p.Name != name {
			t.Fatalf("%s: no preset of that name", name)
		}
		words := []struct {
			what   string
			fg, bg uint32
		}{
			{"text on the ground", p.Text, p.Ground},
			{"text on a panel", p.Text, b.Panel},
			{"text on a border fill", p.Text, b.Border},
			{"muted text on the ground", p.Dim, p.Ground},
			{"muted text on a panel", p.Dim, b.Panel},
			{"a link on the ground", p.Accent, p.Ground},
			{"a link on a panel", p.Accent, b.Panel},
			{"words on primary", b.OnPrimary, b.Primary},
			{"words on pressed", b.OnPrimary, b.Pressed},
			{"words on the header", HeaderWords, b.Header},
			{"words on a header button", HeaderWords, b.HeaderButton},
			{"an error on the ground", b.Error, p.Ground},
			{"an error on a panel", b.Error, b.Panel},
			{"words on a danger button", b.OnError, b.Error},
			{"a success on a panel", b.Success, b.Panel},
			{"primary words on a panel (secondary button)", b.Primary, b.Panel},
		}
		for _, w := range words {
			if c := Contrast(w.fg, w.bg); c < 4.5 {
				t.Errorf("%s: %s is %.2f:1", name, w.what, c)
			}
		}
		controls := []struct {
			what   string
			fg, bg uint32
		}{
			{"a field's outline on a panel", b.ControlBorder, b.Panel},
			{"a field's outline on the ground", b.ControlBorder, p.Ground},
			{"a switch on, on a panel", b.Primary, b.Panel},
			{"a switch on, on the ground", b.Primary, p.Ground},
			{"the knob on a switch that is on", b.OnPrimary, b.Primary},
			{"the focus outline on a panel", b.Primary, b.Panel},
			{"a selection on the ground", b.Primary, p.Ground},
		}
		// The white knob of a switch that is off shows on its track, or by its outline where it does not.
		if c := max(Contrast(HeaderWords, b.Border), Contrast(b.ControlBorder, HeaderWords)); c < 3 {
			t.Errorf("%s: the knob of a switch that is off is %.2f:1", name, c)
		}
		for _, c := range controls {
			if r := Contrast(c.fg, c.bg); r < 3 {
				t.Errorf("%s: %s is %.2f:1", name, c.what, r)
			}
		}
	}
}
