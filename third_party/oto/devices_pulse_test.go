//go:build !android && !darwin && !js && !windows && !nintendosdk && !playstation5

package oto

import "testing"

func TestSinkToMoveTo(t *testing.T) {
	last := ""
	step := func(name, wanted, current, standard string, asked, present bool, want string) {
		t.Helper()
		if got := sinkToMoveTo(wanted, current, standard, asked, present, &last); got != want {
			t.Fatalf("%s: moved to %q, want %q", name, got, want)
		}
	}
	step("never chosen", "", "speakers", "speakers", false, false, "")
	step("default chosen, never moved", "", "speakers", "speakers", true, false, "")
	step("choose headphones", "phones", "speakers", "speakers", true, true, "phones")
	step("still there", "phones", "phones", "speakers", false, true, "")
	step("moved in the system mixer", "phones", "hdmi", "speakers", false, true, "")
	step("chosen again", "phones", "hdmi", "speakers", true, true, "phones")
	step("unplugged, already on default", "phones", "speakers", "speakers", false, false, "")
	step("plugged in again", "phones", "speakers", "speakers", false, true, "phones")
	step("back to default", "", "phones", "speakers", true, false, "speakers")
	step("the default changes", "", "speakers", "hdmi", false, false, "hdmi")
}
