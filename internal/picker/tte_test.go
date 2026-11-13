package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// tteStyles are the Highlights played by a tuiffects effect.
var tteStyles = []settings.Highlight{
	settings.HighlightDecrypt, settings.HighlightVhstape, settings.HighlightUnstable,
	settings.HighlightSweep, settings.HighlightMatrix, settings.HighlightBinarypath,
}

// Binarypath builds the run out of streams of 0 and 1, which the run's own text
// never holds, and builds every character at once: upstream's default takes
// them one at a time, which on a short run is slow.
func TestBinarypathStreamsDigitsOverTheRun(t *testing.T) {
	const run = "web-prod"
	digits := false
	for phase := range 200 {
		out := ansi.Strip(renderHighlight(settings.HighlightBinarypath, run, 0, phase))
		digits = digits || strings.ContainsAny(out, "01")
	}
	if !digits {
		t.Errorf("binarypath never drew a 0 or a 1 over %q", run)
	}
}

func TestTTEHighlightsAreAnimated(t *testing.T) {
	for _, s := range tteStyles {
		if !Animated(s) {
			t.Errorf("%s is not Animated", s)
		}
	}
}

func TestTTEHighlightKeepsTheRunsWidthAtEveryPhase(t *testing.T) {
	const run = "web-prod"
	for _, s := range tteStyles {
		for phase := range 200 {
			got := ansi.Strip(renderHighlight(s, run, 0, phase))
			if w := ansi.StringWidth(got); w != len(run) {
				t.Fatalf("%s phase %d: drew %d cells, want %d: %q", s, phase, w, len(run), got)
			}
		}
	}
}

func TestTTEHighlightAnimatesAndSettlesOnTheRunText(t *testing.T) {
	const run = "web-prod"
	for _, s := range tteStyles {
		seen := map[string]bool{}
		settled := false
		for phase := range 200 {
			out := renderHighlight(s, run, 0, phase)
			seen[out] = true
			settled = settled || ansi.Strip(out) == run
		}
		if len(seen) < 5 {
			t.Errorf("%s drew %d distinct frames in 200 phases, want at least 5", s, len(seen))
		}
		if !settled {
			t.Errorf("%s never showed the run's own text", s)
		}
	}
}

func TestTTEHighlightIsTheSameFrameAtTheSamePhase(t *testing.T) {
	for _, s := range tteStyles {
		for phase := range 40 {
			a := renderHighlight(s, "web-prod", 0, phase)
			b := renderHighlight(s, "web-prod", 0, phase)
			if a != b {
				t.Fatalf("%s phase %d: two draws differ:\n%q\n%q", s, phase, a, b)
			}
		}
	}
}

func TestTTEHighlightRewindsToTheSameFirstFrame(t *testing.T) {
	for _, s := range tteStyles {
		first := renderHighlight(s, "rewind-me", 0, 0)
		for phase := 1; phase < 60; phase++ {
			renderHighlight(s, "rewind-me", 0, phase)
		}
		if again := renderHighlight(s, "rewind-me", 0, 0); again != first {
			t.Errorf("%s: phase 0 after phase 59 differs from the first phase 0:\n%q\n%q", s, first, again)
		}
	}
}

// Two rows that match the same text must not play the same glyphs.
func TestTTEHighlightDiffersBetweenRowsThatMatchTheSameText(t *testing.T) {
	marks := []bool{true, true, true, false, false, false}
	for _, s := range tteStyles {
		if s == settings.HighlightSweep {
			continue // a colour wipe: it draws no random glyphs to tell apart
		}
		differs := false
		for phase := range 60 {
			a := highlight("web-01", marks, 6, s, phase)
			b := highlight("web-02", marks, 6, s, phase)
			differs = differs || ansi.Strip(a)[:3] != ansi.Strip(b)[:3]
		}
		if !differs {
			t.Errorf("%s: web-01 and web-02 drew the same glyphs at every phase", s)
		}
	}
}

func TestRadarAndCrtAnimateAndKeepTheRunsText(t *testing.T) {
	const run = "web-prod"
	for _, s := range []settings.Highlight{settings.HighlightRadar, settings.HighlightCrt} {
		seen := map[string]bool{}
		for phase := range 120 {
			out := renderHighlight(s, run, 3, phase)
			seen[out] = true
			if got := ansi.Strip(out); got != run {
				t.Fatalf("%s phase %d: drew %q, want %q", s, phase, got, run)
			}
		}
		if len(seen) < 20 {
			t.Errorf("%s drew %d distinct frames in 120 phases, want at least 20", s, len(seen))
		}
	}
}

func TestTTEHighlightFallsBackToPlainOnWideRunes(t *testing.T) {
	for _, s := range tteStyles {
		if got, want := renderHighlight(s, "日本", 0, 3), hlStyle.Render("日本"); got != want {
			t.Errorf("%s: wide run drew %q, want the plain highlight %q", s, got, want)
		}
	}
}

// ttePlayAndRest is how many Phases style s's effect plays over run, and then
// how many it shows the settled text before it plays again.
func ttePlayAndRest(s settings.Highlight, run string, salt uint64) (play, rest int) {
	key := tteKey{s, salt, run}
	sim := newTTESim(key, 0, 0)
	for sim.live {
		sim.step(key)
		play++
	}
	for sim.cycle == 0 {
		sim.step(key)
		rest++
	}
	return play, rest
}

func TestDecryptRevealsInAboutFourSecondsAndRestsForTwo(t *testing.T) {
	const phase = 80 // ms
	for salt := range uint64(20) {
		play, rest := ttePlayAndRest(settings.HighlightDecrypt, "web-prod", salt)
		if got := play * phase; got > 4500 {
			t.Errorf("salt %d: decrypt played for %dms, want at most 4500ms", salt, got)
		}
		if got := rest * phase; got < 2000 {
			t.Errorf("salt %d: decrypt rested for %dms, want at least 2000ms", salt, got)
		}
	}
}

func TestOtherTTEHighlightsKeepTheirRest(t *testing.T) {
	for _, s := range tteStyles[1:] {
		if _, rest := ttePlayAndRest(s, "web-prod", 0); rest != 11 {
			t.Errorf("%s rested for %d Phases, want 11 (tteHoldPhases plus the Phase that replays)", s, rest)
		}
	}
}
