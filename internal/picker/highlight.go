package picker

import (
	"fmt"
	"math"

	"github.com/charmbracelet/lipgloss"
)

// HighlightStyle is how the Picker draws the Highlight: the characters of a
// Host list row, Host header or Source tile that matched the Query.
type HighlightStyle int

const (
	// HighlightUnderline is bold and underlined, which survives terminals and
	// themes where colour does not.
	HighlightUnderline HighlightStyle = iota
	HighlightAmber                    // amber, bold, underlined
	HighlightPill                     // dark text on a yellow background
	HighlightOrchid                   // pink text on a dim purple background
	HighlightCyan                     // cyan, bold, underlined
	HighlightSunset                   // gradient: purple, pink, orange, yellow
	HighlightAurora                   // gradient: green, teal, blue, violet
	HighlightOcean                    // gradient: deep blue, cyan, seafoam
	HighlightEmber                    // gradient: red, orange, gold
	HighlightShimmer                  // HighlightSunset, sweeping along the text
	HighlightRainbow                  // animated: every hue, sweeping along the text
	HighlightTide                     // HighlightOcean, sweeping along the text
	HighlightBorealis                 // HighlightAurora, sweeping along the text
	HighlightLava                     // HighlightEmber, sweeping the other way
	HighlightPulse                    // animated: the match breathes between dim violet and gold
	HighlightScanner                  // animated: a white spotlight sweeps back and forth
	HighlightSparkle                  // animated: amber with characters twinkling white
)

// gradientPeriod is how many cells one pass through a gradient spans.
const gradientPeriod = 16

// gradients are cyclic colour stops: the last stop repeats the first so a
// gradient has no seam where it wraps.
var gradients = map[HighlightStyle][]string{
	HighlightSunset:  {"#C792EA", "#EE82B0", "#FF8F6B", "#FFD866", "#FF8F6B", "#EE82B0", "#C792EA"},
	HighlightAurora:  {"#5CFFA8", "#3DDBD9", "#4D9CFF", "#B08CFF", "#4D9CFF", "#3DDBD9", "#5CFFA8"},
	HighlightOcean:   {"#3A6FF7", "#2CC4F0", "#7DF5D0", "#2CC4F0", "#3A6FF7"},
	HighlightEmber:   {"#FF4D4D", "#FF8A3D", "#FFD23F", "#FF8A3D", "#FF4D4D"},
	HighlightRainbow: {"#FF5C5C", "#FFD23F", "#5CFF8A", "#3DDBD9", "#4D7CFF", "#C45CFF", "#FF5C5C"},
}

func init() {
	gradients[HighlightShimmer] = gradients[HighlightSunset]
	gradients[HighlightTide] = gradients[HighlightOcean]
	gradients[HighlightBorealis] = gradients[HighlightAurora]
	gradients[HighlightLava] = gradients[HighlightEmber]
}

var (
	amberStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD866")).Bold(true).Underline(true)
	pillStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#1A1A1A")).Background(lipgloss.Color("#FFD866")).Bold(true)
	orchidStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF79C6")).Background(lipgloss.Color("#3B2A4F")).Bold(true)
	cyanStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#4DE1FF")).Bold(true).Underline(true)
)

// Animated reports whether the style changes over time, so the driver should
// advance Model.Phase on a tick.
func (s HighlightStyle) Animated() bool { return s >= HighlightShimmer }

// render draws one run of matched text. start is the run's rune offset in its
// string and phase the animation step; both only matter to gradients.
func (s HighlightStyle) render(run string, start, phase int) string {
	switch s {
	case HighlightAmber:
		return amberStyle.Render(run)
	case HighlightPill:
		return pillStyle.Render(run)
	case HighlightOrchid:
		return orchidStyle.Render(run)
	case HighlightCyan:
		return cyanStyle.Render(run)
	case HighlightPulse:
		// One colour for the whole run, breathing with a 24-step cycle.
		w := (1 + math.Sin(2*math.Pi*float64(phase)/24)) / 2
		return boldFg(blend("#7A5FB0", "#FFD866", w)).Render(run)
	}
	if stops, ok := gradients[s]; ok {
		dir := 1
		if s == HighlightLava {
			dir = -1
		}
		return perRune(run, func(i int) string { return gradientColor(stops, start+i+dir*phase) })
	}
	switch s {
	case HighlightScanner:
		return perRune(run, func(i int) string {
			d := math.Abs(float64(start + i - pingPong(phase, 32)))
			return blend("#6B5B95", "#FFFFFF", math.Max(0, 1-d/4))
		})
	case HighlightSparkle:
		return perRune(run, func(i int) string {
			if twinkle(start+i, phase/2) {
				return "#FFFFFF"
			}
			return "#FFC940"
		})
	}
	return hlStyle.Render(run)
}

// gradientColor is the colour at cell pos along a cyclic gradient, linearly
// interpolated between stops in RGB.
func gradientColor(stops []string, pos int) string {
	pos = (pos%gradientPeriod + gradientPeriod) % gradientPeriod
	f := float64(pos) / gradientPeriod * float64(len(stops)-1)
	i := min(int(f), len(stops)-2)
	t := f - float64(i)
	return blend(stops[i], stops[i+1], t)
}

func parseHex(s string) [3]int {
	var c [3]int
	fmt.Sscanf(s, "#%02x%02x%02x", &c[0], &c[1], &c[2])
	return c
}

func boldFg(hex string) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Bold(true)
}

// perRune renders each rune of run bold in the colour colour(i) gives it.
func perRune(run string, colour func(i int) string) string {
	out := ""
	for i, r := range []rune(run) {
		out += boldFg(colour(i)).Render(string(r))
	}
	return out
}

// blend mixes hex colours a and b in RGB; t=0 is a, t=1 is b.
func blend(a, b string, t float64) string {
	ca, cb := parseHex(a), parseHex(b)
	var c [3]int
	for k := range c {
		c[k] = ca[k] + int(float64(cb[k]-ca[k])*t+0.5)
	}
	return fmt.Sprintf("#%02X%02X%02X", c[0], c[1], c[2])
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
// in seven, so a sparkle needs no state between frames.
func twinkle(cell, step int) bool {
	h := uint32(cell)*2654435761 ^ uint32(step)*40503
	h ^= h >> 15
	h *= 2246822519
	h ^= h >> 13
	return h%7 == 0
}
