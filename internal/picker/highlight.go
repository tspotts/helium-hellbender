package picker

import (
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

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
	HighlightMatrix                   // animated: green characters flickering like falling code
	HighlightFire                     // animated: every character flickers between red and gold
	HighlightDisco                    // animated: every character jumps to a new hue, slowly
	HighlightHeartbeat                // animated: the match beats twice, then rests
	HighlightGlitch                   // animated: cyan, with cells glitching magenta and white
	HighlightNeon                     // animated: a pink sign that now and then flickers out
	HighlightComet                    // animated: a white-hot head with a fading tail, looping
	HighlightFrost                    // animated: icy blue shimmer with white sparkles
	HighlightWave                     // animated: a travelling swell of brightness
	HighlightPlasma                   // animated: drifting interference of two sine waves, in every hue
	HighlightLightning                // animated: dim storm blue with sudden white flashes
	HighlightCandle                   // animated: a warm glow that wavers smoothly
	HighlightStardust                 // animated: violet with gold and white stars
	HighlightRipple                   // animated: rings of light spreading from the middle of the match
	HighlightBarber                   // animated: red, white and blue stripes rolling along
	HighlightMarquee                  // animated: chaser lights running along the text
	HighlightSynthwave                // animated: pink, purple and blue, sweeping along the text
	HighlightToxic                    // animated: lime, green and violet, sweeping along the text
	HighlightGilded                   // animated: gold with a white glint that sweeps past now and then
	HighlightCursor                   // animated: a deep green block cursor bouncing along the matched text
)

// gradientPeriod is how many cells one pass through a gradient spans.
const gradientPeriod = 16

// gradients are cyclic colour stops: the last stop repeats the first so a
// gradient has no seam where it wraps.
var gradients = map[HighlightStyle][]string{
	HighlightSunset:    {"#C792EA", "#EE82B0", "#FF8F6B", "#FFD866", "#FF8F6B", "#EE82B0", "#C792EA"},
	HighlightAurora:    {"#5CFFA8", "#3DDBD9", "#4D9CFF", "#B08CFF", "#4D9CFF", "#3DDBD9", "#5CFFA8"},
	HighlightOcean:     {"#3A6FF7", "#2CC4F0", "#7DF5D0", "#2CC4F0", "#3A6FF7"},
	HighlightEmber:     {"#FF4D4D", "#FF8A3D", "#FFD23F", "#FF8A3D", "#FF4D4D"},
	HighlightSynthwave: {"#FF3CAC", "#784BA0", "#2B86C5", "#784BA0", "#FF3CAC"},
	HighlightToxic:     {"#B6FF3C", "#2BD67B", "#7A2CFF", "#2BD67B", "#B6FF3C"},
	HighlightFrost:     {"#8FD3FF", "#E8F8FF", "#8FD3FF"},
	HighlightRainbow:   {"#FF5C5C", "#FFD23F", "#5CFF8A", "#3DDBD9", "#4D7CFF", "#C45CFF", "#FF5C5C"},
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
		sparkles := s == HighlightFrost
		dir := 1
		if s == HighlightLava {
			dir = -1
		}
		return perRune(run, func(i int) string {
			if sparkles && twinkle(start+i, phase/2) {
				return "#FFFFFF"
			}
			return gradientColor(stops, start+i+dir*phase)
		})
	}
	switch s {
	case HighlightMatrix:
		return perRune(run, func(i int) string {
			return blend("#0B4F1A", "#B6FFB0", float64(cellHash(start+i, phase/3)%100)/99)
		})
	case HighlightFire:
		return perRune(run, func(i int) string {
			return gradientColor(gradients[HighlightEmber], int(cellHash(start+i, phase/2)%gradientPeriod))
		})
	case HighlightDisco:
		// A new hue every third step (about four a second) keeps the flashing gentle.
		return perRune(run, func(i int) string {
			return gradientColor(gradients[HighlightRainbow], int(cellHash(start+i, phase/3)%gradientPeriod))
		})
	case HighlightHeartbeat:
		// A 14-step cycle: a full beat at step 0 and a softer one at step 3.
		x := float64(phase % 14)
		w := math.Max(math.Exp(-x*x/1.5), 0.7*math.Exp(-(x-3)*(x-3)/1.5))
		return boldFg(blend("#8A1C3C", "#FF4D6D", w)).Render(run)
	case HighlightGlitch:
		return perRune(run, func(i int) string {
			h := cellHash(start+i, phase/2)
			switch {
			case h%9 != 0:
				return "#4DE1FF"
			case h&0x100 == 0:
				return "#FF2E93"
			}
			return "#FFFFFF"
		})
	case HighlightNeon:
		if cellHash(0, phase/2)%17 == 0 {
			return boldFg("#5A2A52").Render(run)
		}
		return boldFg("#FF5FD2").Render(run)
	case HighlightComet:
		return perRune(run, func(i int) string {
			behind := ((phase-(start+i))%32 + 32) % 32
			if behind >= 10 {
				return "#5A3A3A"
			}
			if behind == 0 {
				return "#FFFFFF"
			}
			return blend("#FFB347", "#5A3A3A", float64(behind)/10)
		})
	case HighlightWave:
		return perRune(run, func(i int) string {
			w := (1 + math.Sin(2*math.Pi*float64(start+i-phase)/12)) / 2
			return blend("#B8860B", "#FFF3B0", w)
		})
	case HighlightPlasma:
		return perRune(run, func(i int) string {
			c := float64(start + i)
			v := math.Sin(c/3+float64(phase)/5) + math.Sin(c/5-float64(phase)/7)
			return gradientColor(gradients[HighlightRainbow], int((v+2)/4*(gradientPeriod-0.01)))
		})
	case HighlightLightning:
		switch cellHash(0, phase/2) % 11 {
		case 0:
			return boldFg("#F2F7FF").Render(run)
		case 1:
			return boldFg("#9DB7FF").Render(run)
		}
		return boldFg("#4A5A86").Render(run)
	case HighlightCandle:
		// Smooth noise: ease between a random level per two steps.
		k := phase / 2
		a, b := float64(cellHash(0, k)%100)/99, float64(cellHash(0, k+1)%100)/99
		w := a + (b-a)*float64(phase%2)/2
		return boldFg(blend("#C2571A", "#FFD27A", w)).Render(run)
	case HighlightStardust:
		return perRune(run, func(i int) string {
			switch r := cellHash(start+i, phase/3) % 10; {
			case r == 0:
				return "#FFFFFF"
			case r < 3:
				return "#FFD866"
			}
			return "#8F6FD6"
		})
	case HighlightRipple:
		mid := utf8.RuneCountInString(run) / 2
		return perRune(run, func(i int) string {
			d := math.Abs(float64(i - mid))
			return blend("#0E5A78", "#7DF5FF", (1+math.Sin(2*math.Pi*(d-float64(phase))/10))/2)
		})
	case HighlightBarber:
		stripes := []string{"#FF4D4D", "#FFFFFF", "#4D7CFF"}
		return perRune(run, func(i int) string { return stripes[((start+i-phase)%6+6)%6/2] })
	case HighlightMarquee:
		return perRune(run, func(i int) string {
			if ((start+i-phase/2)%3+3)%3 == 0 {
				return "#FFE08A"
			}
			return "#8A6A1E"
		})
	case HighlightGilded:
		glint := phase%48 - 8
		return perRune(run, func(i int) string {
			d := math.Abs(float64(start + i - glint))
			return blend("#C9962B", "#FFFFFF", math.Max(0, 1-d/3))
		})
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

const (
	cursorBg      = "#1E9E43" // the block
	cursorMatchFg = "#4ADE80" // matched characters the block is not on
)

// renderCursor draws rs with a deep green block cursor bouncing along the
// matched characters only, from the first to the last and back, one match per
// step. Unmatched characters stay plain and are never covered; with no match
// there is no cursor. Matched characters are bold green.
func renderCursor(rs []rune, marks []bool, phase int) string {
	var matched []int
	for i := range rs {
		if marks[i] {
			matched = append(matched, i)
		}
	}
	at := -1
	if len(matched) > 0 {
		at = matched[pingPong(phase/2, max(len(matched)-1, 1))%len(matched)]
	}
	cursor := lipgloss.NewStyle().Foreground(lipgloss.Color("#FFFFFF")).Background(lipgloss.Color(cursorBg)).Bold(true)
	var b strings.Builder
	for i, r := range rs {
		switch {
		case i == at:
			b.WriteString(cursor.Render(string(r)))
		case marks[i]:
			b.WriteString(boldFg(cursorMatchFg).Render(string(r)))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
