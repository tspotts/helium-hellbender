package picker

import (
	"fmt"
	"math"
	"sync"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// The Highlight colour maths: hex colours in, hex colours out, with no
// terminal or rendering library behind it. highlight.go turns the colours into
// styled text.

// gradientPeriod is how many cells one pass through a gradient spans.
const gradientPeriod = 16

// gradients are cyclic colour stops: the last stop repeats the first so a
// gradient has no seam where it wraps.
var gradients = map[settings.Highlight][]string{
	settings.HighlightSunset:    {"#C792EA", "#EE82B0", "#FF8F6B", "#FFD866", "#FF8F6B", "#EE82B0", "#C792EA"},
	settings.HighlightAurora:    {"#5CFFA8", "#3DDBD9", "#4D9CFF", "#B08CFF", "#4D9CFF", "#3DDBD9", "#5CFFA8"},
	settings.HighlightOcean:     {"#3A6FF7", "#2CC4F0", "#7DF5D0", "#2CC4F0", "#3A6FF7"},
	settings.HighlightEmber:     {"#FF4D4D", "#FF8A3D", "#FFD23F", "#FF8A3D", "#FF4D4D"},
	settings.HighlightSynthwave: {"#FF3CAC", "#784BA0", "#2B86C5", "#784BA0", "#FF3CAC"},
	settings.HighlightToxic:     {"#B6FF3C", "#2BD67B", "#7A2CFF", "#2BD67B", "#B6FF3C"},
	settings.HighlightFrost:     {"#8FD3FF", "#E8F8FF", "#8FD3FF"},
	settings.HighlightRainbow:   {"#FF5C5C", "#FFD23F", "#5CFF8A", "#3DDBD9", "#4D7CFF", "#C45CFF", "#FF5C5C"},
}

func init() {
	gradients[settings.HighlightShimmer] = gradients[settings.HighlightSunset]
	gradients[settings.HighlightTide] = gradients[settings.HighlightOcean]
	gradients[settings.HighlightBorealis] = gradients[settings.HighlightAurora]
	gradients[settings.HighlightLava] = gradients[settings.HighlightEmber]
}

// gradientColours memoises gradientColor: a gradient has gradientPeriod
// colours, so each is blended once, keyed by the address and length of the
// gradient's stops (the stops are package-level and never move).
var gradientColours sync.Map // gradientKey -> *[gradientPeriod]string

type gradientKey struct {
	first *string
	n     int
}

// gradientColor is the colour at cell pos along a cyclic gradient, linearly
// interpolated between stops in RGB.
func gradientColor(stops []string, pos int) string {
	pos = (pos%gradientPeriod + gradientPeriod) % gradientPeriod
	tbl, ok := gradientColours.Load(gradientKey{&stops[0], len(stops)})
	if !ok {
		var built [gradientPeriod]string
		for p := range built {
			f := float64(p) / gradientPeriod * float64(len(stops)-1)
			i := min(int(f), len(stops)-2)
			built[p] = blend(stops[i], stops[i+1], f-float64(i))
		}
		tbl, _ = gradientColours.LoadOrStore(gradientKey{&stops[0], len(stops)}, &built)
	}
	return tbl.(*[gradientPeriod]string)[pos]
}

// hexDigit is the value of the hex digit c, upper or lower case.
func hexDigit(c byte) int {
	switch {
	case c >= 'a':
		return int(c-'a') + 10
	case c >= 'A':
		return int(c-'A') + 10
	}
	return int(c - '0')
}

// parseHex reads a colour written #RRGGBB.
func parseHex(s string) [3]int {
	var c [3]int
	for k := range c {
		c[k] = hexDigit(s[1+2*k])<<4 | hexDigit(s[2+2*k])
	}
	return c
}

// blend mixes hex colours a and b in RGB; t=0 is a, t=1 is b.
func blend(a, b string, t float64) string {
	ca, cb := parseHex(a), parseHex(b)
	var c [3]int
	for k := range c {
		c[k] = ca[k] + int(float64(cb[k]-ca[k])*t+0.5)
		if c[k] < 0 || c[k] > 255 {
			// Not a colour; keep what %02X has always printed for it.
			return fmt.Sprintf("#%02X%02X%02X", c[0], c[1], c[2])
		}
	}
	const digits = "0123456789ABCDEF"
	return string([]byte{'#',
		digits[c[0]>>4], digits[c[0]&15],
		digits[c[1]>>4], digits[c[1]&15],
		digits[c[2]>>4], digits[c[2]&15]})
}

// pingPong folds step into 0..n and back, so a spotlight bounces.
func pingPong(step, n int) int {
	m := step % (2 * n)
	if m > n {
		m = 2*n - m
	}
	return m
}

// twinkle is a stable pseudo-random choice per cell and step, about one cell
// in seven, so the sparkling styles need no state between frames.
func twinkle(cell, step int) bool { return cellHash(cell, step)%7 == 0 }

// cellHash mixes a cell and a step into a stable pseudo-random number.
func cellHash(cell, step int) uint32 {
	h := uint32(cell)*2654435761 ^ uint32(step)*40503
	h ^= h >> 15
	h *= 2246822519
	h ^= h >> 13
	return h
}

func clamp01(x float64) float64 { return math.Max(0, math.Min(1, x)) }

// smoothstep eases x, clamped to 0..1, with no slope at either end.
func smoothstep(x float64) float64 {
	x = clamp01(x)
	return x * x * (3 - 2*x)
}
