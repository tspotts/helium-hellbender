package picker

import (
	"math"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

const (
	// ClipFloorSeconds is the shortest a gallery clip of an animated style plays,
	// so a style that loops in a second or two still shows a few repeats.
	ClipFloorSeconds = 4.0
	// clipRestSeconds is what a clip shows past one whole loop, so the end of the
	// effect is seen before the GIF starts over.
	clipRestSeconds = 1.0
	// clipMatched is how many cells the gallery scene matches ("web prod"), for
	// the styles whose loop grows with the match.
	clipMatched = 7
	// phaseSeconds is one Phase: the 80ms animation timer.
	phaseSeconds = 0.08
)

// ClipSeconds is how long the gallery clip of style s plays, 0 for a static
// style (its demo is a still). It is one whole loop of the animation plus a
// short rest, and never less than ClipFloorSeconds. scripts/demo asks for it
// through `hh __highlights`, so a clip's length lives beside its animation.
func ClipSeconds(s settings.Highlight) float64 {
	if !Animated(s) {
		return 0
	}
	return math.Max(ClipFloorSeconds, float64(loopPhases(s))*phaseSeconds+clipRestSeconds)
}

// loopPhases is how many Phases one pass of s's animation takes before it
// repeats; 0 for a style with no loop worth showing whole (a flicker, or a
// drift whose period is long next to a clip), which the floor covers.
func loopPhases(s settings.Highlight) int {
	switch s {
	case settings.HighlightShimmer, settings.HighlightRainbow, settings.HighlightTide,
		settings.HighlightBorealis, settings.HighlightLava, settings.HighlightSynthwave,
		settings.HighlightToxic, settings.HighlightFrost:
		return gradientPeriod
	case settings.HighlightPulse:
		return 24
	case settings.HighlightHeartbeat:
		return 14
	case settings.HighlightComet:
		return 32
	case settings.HighlightWave:
		return 12
	case settings.HighlightBarber, settings.HighlightMarquee:
		return 6
	case settings.HighlightGilded:
		return 48
	case settings.HighlightScanner:
		return 2 * 32 // out and back
	case settings.HighlightRipple:
		return 10
	case settings.HighlightRadar:
		return 27 // 40 cells at 1.5 a phase
	case settings.HighlightCrt:
		return 30
	case settings.HighlightShuriken:
		return shurikenCycle
	case settings.HighlightBlackhole:
		return blackholeCycle / blackholeSpeed
	case settings.HighlightFade:
		return int(math.Ceil(fadeCycle))
	case settings.HighlightMelt, settings.HighlightDrip:
		return meltCycle
	case settings.HighlightCursor:
		return 2 * 2 * (clipMatched - 1) // out and back, two Phases a cell
	case settings.HighlightSpinline:
		return int(math.Ceil(2 * (clipMatched - 1) * 7 / 5.0)) // out and back, 5 cells every 7 Phases
	case settings.HighlightPacman:
		// Both directions: two passes of period steps, pacmanStepPhases a step.
		return 2 * (clipMatched + pacmanLag + pacmanWake + 1) * pacmanStepPhases
	}
	if isTTE(s) {
		return tteLoopPhases(s)
	}
	return 0
}

// tteLoopPhases is how many Phases the tuiffects effect of s plays over the
// gallery's match, then rests, measured from the effect itself so a change to
// an effect changes its clip.
func tteLoopPhases(s settings.Highlight) int {
	key := tteKey{s, 0, "webprod"}
	sim := newTTESim(key, 0, 0)
	live := 0
	for sim.live {
		sim.step(key)
		live++
	}
	return live + holdPhases(s)
}
