package picker

import (
	"testing"
	"time"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// The renderer's frame rate is a pure function of the Highlight style: a static
// style redraws only on a key press or a Caret blink, an Animated one on every
// Phase.
func TestRendererFPSPerHighlightStyle(t *testing.T) {
	for _, c := range []struct {
		name  string
		style settings.Highlight
		want  int
	}{
		{"static underline", settings.HighlightUnderline, 10},
		{"animated plasma", settings.HighlightPlasma, 25},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := rendererFPS(c.style); got != c.want {
				t.Fatalf("rendererFPS(%v) = %d, want %d", c.style, got, c.want)
			}
		})
	}
}

// An Animated style must not drop a Phase: the renderer has to be able to draw
// at least once per shimmer tick.
func TestRendererFPSKeepsUpWithAnimation(t *testing.T) {
	ticksPerSecond := float64(time.Second) / float64(shimmerEvery)
	for _, name := range settings.HighlightNames() {
		s, err := settings.ParseHighlight(name)
		if err != nil {
			t.Fatal(err)
		}
		if !Animated(s) {
			continue
		}
		if fps := float64(rendererFPS(s)); fps < ticksPerSecond {
			t.Errorf("%v: %v fps is below the animation's %.1f Phases a second", s, fps, ticksPerSecond)
		}
	}
}

// A Phase should land on whole frames: the frame period has to divide the
// shimmer period exactly, or frames fall unevenly against Phases.
func TestRendererFPSDividesShimmerPeriod(t *testing.T) {
	for _, name := range settings.HighlightNames() {
		s, err := settings.ParseHighlight(name)
		if err != nil {
			t.Fatal(err)
		}
		if !Animated(s) {
			continue
		}
		fps := rendererFPS(s)
		if time.Second%time.Duration(fps) != 0 {
			t.Errorf("%v: %d fps has no whole-nanosecond frame period", s, fps)
			continue
		}
		if period := time.Second / time.Duration(fps); shimmerEvery%period != 0 {
			t.Errorf("%v: frame period %v does not divide the %v shimmer period", s, period, shimmerEvery)
		}
	}
}
