package picker

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// phaseSeconds is one Phase, the 80ms animation timer.
const phaseSeconds = 0.08

func allHighlights(t *testing.T) map[string]settings.Highlight {
	t.Helper()
	all := map[string]settings.Highlight{}
	for _, name := range settings.HighlightNames() {
		h, err := settings.ParseHighlight(name)
		if err != nil {
			t.Fatal(err)
		}
		all[name] = h
	}
	return all
}

// A gallery clip is the demo of one Highlight style; a static style is a still
// and has no length.
func TestClipSecondsIsZeroForStaticStylesAndAtLeastTheFloorForAnimatedOnes(t *testing.T) {
	for name, h := range allHighlights(t) {
		got := ClipSeconds(h)
		switch {
		case !Animated(h) && got != 0:
			t.Errorf("%s is static but ClipSeconds = %.2f", name, got)
		case Animated(h) && got < ClipFloorSeconds:
			t.Errorf("%s: ClipSeconds = %.2f, want at least the %.0fs floor", name, got, ClipFloorSeconds)
		}
	}
}

// The styles with a loop longer than the floor are shown for the whole loop, so
// one clip plays the effect once start to end.
func TestClipSecondsCoversTheWholeLoopOfTheLongStyles(t *testing.T) {
	loops := map[string]int{ // Phases in one pass, from the cycle constants in highlight.go
		"melt":    meltCycle,
		"drip":    meltCycle,
		"scanner": 64,
		"gilded":  48,
	}
	for name, phases := range loops {
		h := allHighlights(t)[name]
		if got, want := ClipSeconds(h), float64(phases)*phaseSeconds; got < want {
			t.Errorf("%s: ClipSeconds = %.2f, shorter than its %.2fs loop", name, got, want)
		}
	}
}

// A tuiffects effect plays until it is done, rests, and starts again; its clip
// shows at least the play and the rest, measured from the effect itself.
func TestClipSecondsCoversTheTuiffectsPlayAndRest(t *testing.T) {
	for name, h := range allHighlights(t) {
		if !isTTE(h) {
			continue
		}
		key := tteKey{h, 0, "webprod"}
		sim := newTTESim(key, 0, 0)
		live := 0
		for sim.live {
			sim.step(key)
			live++
		}
		want := float64(live+holdPhases(h)) * phaseSeconds
		if got := ClipSeconds(h); got < want {
			t.Errorf("%s: ClipSeconds = %.2f, shorter than the %.2fs it plays and rests", name, got, want)
		}
	}
}
