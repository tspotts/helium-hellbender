package picker

import (
	"fmt"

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
	HighlightShimmer: nil, // set in init: the sunset stops
}

func init() { gradients[HighlightShimmer] = gradients[HighlightSunset] }

var (
	amberStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD866")).Bold(true).Underline(true)
	pillStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#1A1A1A")).Background(lipgloss.Color("#FFD866")).Bold(true)
	orchidStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF79C6")).Background(lipgloss.Color("#3B2A4F")).Bold(true)
	cyanStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#4DE1FF")).Bold(true).Underline(true)
)

// Animated reports whether the style changes over time, so the driver should
// advance Model.Phase on a tick.
func (s HighlightStyle) Animated() bool { return s == HighlightShimmer }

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
	case HighlightSunset, HighlightAurora, HighlightOcean, HighlightEmber, HighlightShimmer:
		stops := gradients[s]
		out := ""
		for i, r := range []rune(run) {
			c := gradientColor(stops, start+i+phase)
			out += lipgloss.NewStyle().Foreground(lipgloss.Color(c)).Bold(true).Render(string(r))
		}
		return out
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
	a, b := parseHex(stops[i]), parseHex(stops[i+1])
	var c [3]int
	for k := range c {
		c[k] = a[k] + int(float64(b[k]-a[k])*t+0.5)
	}
	return fmt.Sprintf("#%02X%02X%02X", c[0], c[1], c[2])
}

func parseHex(s string) [3]int {
	var c [3]int
	fmt.Sscanf(s, "#%02x%02x%02x", &c[0], &c[1], &c[2])
	return c
}
