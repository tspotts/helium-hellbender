package picker

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// fadeLoop is the phases in one fade, three seconds at 80ms a phase. A fade
// darkens for most of it and comes back in the last few phases.
const fadeLoop = 37.5

// fadePhases is the whole phases that cover one loop.
const fadePhases = 38

func fade(t *testing.T, name string, marks []bool, phase int) []cell {
	t.Helper()
	return decode(t, highlight(name, marks, 40, settings.HighlightFade, phase))
}

func TestFadeAtRestIsBoldWhiteAndUnmatchedTextIsUntouched(t *testing.T) {
	withColor(t)
	marks := []bool{false, false, false, false, true, true, true, true, false, false, false}
	got := fade(t, "web-prod-01", marks, 0)
	if runes(got) != "web-prod-01" {
		t.Fatalf("text = %q", runes(got))
	}
	for i, c := range got {
		if marks[i] && (!c.bold || c.underline || c.fg != "#FFFFFF" || c.bg != "") {
			t.Errorf("matched cell %d (%q) = %+v, want bold white, not underlined", i, c.r, c)
		}
		if !marks[i] && (c.bold || c.fg != "" || c.bg != "") {
			t.Errorf("unmatched cell %d (%q) = %+v, want it untouched", i, c.r, c)
		}
	}
}

func TestFadeDarkensTheWholeMatchTogetherDownToGreyAndNoFurther(t *testing.T) {
	withColor(t)
	marks := allMarked("web-prod")
	lowest := 255
	for phase := 0; phase < fadePhases; phase++ {
		got := fade(t, "web-prod", marks, phase)
		for i, c := range got {
			if c.fg != got[0].fg {
				t.Fatalf("phase %d: cell %d is %s, cell 0 is %s", phase, i, c.fg, got[0].fg)
			}
		}
		red := channel(t, got[0].fg, 0)
		if red < 0x22 {
			t.Errorf("phase %d: %s is darker than the #222222 floor", phase, got[0].fg)
		}
		lowest = min(lowest, red)
	}
	// Whole phases miss the very bottom of the curve by a step or so.
	if lowest > 0x24 {
		t.Errorf("darkest red channel = %#x, want the fade to reach about #222222", lowest)
	}
}

func TestFadeDarkensSlowlyThenComesBackQuickly(t *testing.T) {
	withColor(t)
	marks := allMarked("web-prod")
	var down, up int
	prev := channel(t, fade(t, "web-prod", marks, 0)[0].fg, 0)
	for phase := 1; phase < fadePhases; phase++ {
		red := channel(t, fade(t, "web-prod", marks, phase)[0].fg, 0)
		switch {
		case red < prev:
			down++
		case red > prev:
			up++
		}
		prev = red
	}
	if down < 25 || up < 1 || up > 6 {
		t.Errorf("%d phases darker and %d lighter in one fade, want a long fade out and a short return", down, up)
	}
}

func TestFadeStartsAgainWhiteAfterOneLoop(t *testing.T) {
	withColor(t)
	marks := allMarked("web-prod")
	// Two loops is 75 phases, which is whole, so the fade must be back at rest.
	if got := fade(t, "web-prod", marks, 75)[0]; got.fg != "#FFFFFF" {
		t.Errorf("phase 75 = %+v, want white again", got)
	}
}
