package update

import "testing"

// A fork's release is a fourth number on a project version: past it and its own earlier releases,
// before the next project version.
func TestForkVersionsRank(t *testing.T) {
	for _, v := range []string{"v1.6.63.1", "v1.6.63.12_app", "1.6.63.2"} {
		if err := ValidVersion(v); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
	for _, v := range []string{"v1.6.63.1.2", "v1.6.63.", "v1.6.63.x"} {
		if ValidVersion(v) == nil {
			t.Errorf("%s was taken as a version", v)
		}
	}
	for _, c := range []struct{ offered, running string }{
		{"v1.6.63.1", "v1.6.63"},
		{"v1.6.63.1", "v1.6.63_app1"},
		{"v1.6.63.2", "v1.6.63.1"},
		{"v1.6.64", "v1.6.63.9"},
		{"v1.6.64.1", "v1.6.64"},
	} {
		if !Newer(c.offered, c.running) {
			t.Errorf("%s is not offered over %s", c.offered, c.running)
		}
		if Newer(c.running, c.offered) {
			t.Errorf("%s is offered over %s", c.running, c.offered)
		}
	}
}
