package picker

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"unicode/utf8"

	"charm.land/lipgloss/v2"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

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

var (
	amberStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD866")).Bold(true).Underline(true)
	pillStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#1A1A1A")).Background(lipgloss.Color("#FFD866")).Bold(true)
	orchidStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF79C6")).Background(lipgloss.Color("#3B2A4F")).Bold(true)
	cyanStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#4DE1FF")).Bold(true).Underline(true)
)

// Animated reports whether the style changes over time, so the driver should
// advance Model.Phase on a tick. scripts/demo asks for it, through
// `hh __highlights`, to choose a GIF or a still for a style.
//
// The static styles are listed explicitly; any other style is animated, so a
// new style inserted anywhere in the list cannot change which are.
func Animated(s settings.Highlight) bool {
	switch s {
	case settings.HighlightUnderline, settings.HighlightAmber, settings.HighlightPill,
		settings.HighlightOrchid, settings.HighlightCyan, settings.HighlightSunset,
		settings.HighlightAurora, settings.HighlightOcean, settings.HighlightEmber:
		return false
	}
	return true
}

// render draws one run of matched text. start is the run's rune offset in its
// string and phase the animation step; both only matter to gradients.
func renderHighlight(s settings.Highlight, run string, start, phase int) string {
	switch s {
	case settings.HighlightAmber:
		return amberStyle.Render(run)
	case settings.HighlightPill:
		return pillStyle.Render(run)
	case settings.HighlightOrchid:
		return orchidStyle.Render(run)
	case settings.HighlightCyan:
		return cyanStyle.Render(run)
	case settings.HighlightShuriken:
		// The resting look, which is all a tile draws: the Host list adds the star
		// and the flash through renderShuriken.
		return boldFg(shurikenSteel).Underline(true).Render(run)
	case settings.HighlightBlackhole:
		return renderBlackhole(run, phase)
	case settings.HighlightFade:
		return renderFade(run, phase)
	case settings.HighlightMelt:
		return renderMelt(run, start, phase, meltInkRamp, meltBars)
	case settings.HighlightDrip:
		return renderMelt(run, start, phase, dripIceRamp, dripDots)
	case settings.HighlightPulse:
		// One colour for the whole run, breathing with a 24-step cycle.
		w := (1 + math.Sin(2*math.Pi*float64(phase)/24)) / 2
		return boldFg(blend("#7A5FB0", "#FFD866", w)).Render(run)
	}
	if stops, ok := gradients[s]; ok {
		sparkles := s == settings.HighlightFrost
		dir := 1
		if s == settings.HighlightLava {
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
	case settings.HighlightDecrypt, settings.HighlightVhstape, settings.HighlightUnstable,
		settings.HighlightSweep, settings.HighlightMatrix, settings.HighlightBinarypath:
		return renderTTE(s, run, phase, 0) // drawRuns salts it per row
	case settings.HighlightRadar:
		// A sweep crosses the match every 40 cells' worth of steps; each cell glows
		// as it passes and decays behind it.
		sweep := math.Mod(float64(phase)*1.5, 40)
		return perRune(run, func(i int) string {
			age := sweep - float64(start+i)
			if age < 0 {
				age += 40
			}
			return ramp(radarRamp, math.Exp(-age/7))
		})
	case settings.HighlightCrt:
		// A band of light rolls along the text; each cell flickers a little.
		return perRune(run, func(i int) string {
			d := math.Mod(float64(phase)*0.1-float64(start+i)*0.35+3, 3) - 1.5
			flicker := (float64(cellHash(start+i, phase)%100)/99 - 0.5) * 0.16
			return blend("#38E8B0", "#E8FFF6", clamp01(math.Exp(-d*d*4)+flicker))
		})
	case settings.HighlightFire:
		return perRune(run, func(i int) string {
			return gradientColor(gradients[settings.HighlightEmber], int(cellHash(start+i, phase/2)%gradientPeriod))
		})
	case settings.HighlightDisco:
		// A new hue every third step (about four a second) keeps the flashing gentle.
		return perRune(run, func(i int) string {
			return gradientColor(gradients[settings.HighlightRainbow], int(cellHash(start+i, phase/3)%gradientPeriod))
		})
	case settings.HighlightHeartbeat:
		// A 14-step cycle: a full beat at step 0 and a softer one at step 3.
		x := float64(phase % 14)
		w := math.Max(math.Exp(-x*x/1.5), 0.7*math.Exp(-(x-3)*(x-3)/1.5))
		return boldFg(blend("#8A1C3C", "#FF4D6D", w)).Render(run)
	case settings.HighlightGlitch:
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
	case settings.HighlightNeon:
		if cellHash(0, phase/2)%17 == 0 {
			return boldFg("#5A2A52").Render(run)
		}
		return boldFg("#FF5FD2").Render(run)
	case settings.HighlightComet:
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
	case settings.HighlightWave:
		return perRune(run, func(i int) string {
			w := (1 + math.Sin(2*math.Pi*float64(start+i-phase)/12)) / 2
			return blend("#B8860B", "#FFF3B0", w)
		})
	case settings.HighlightPlasma:
		return perRune(run, func(i int) string {
			c := float64(start + i)
			v := math.Sin(c/3+float64(phase)/5) + math.Sin(c/5-float64(phase)/7)
			return gradientColor(gradients[settings.HighlightRainbow], int((v+2)/4*(gradientPeriod-0.01)))
		})
	case settings.HighlightLightning:
		switch cellHash(0, phase/2) % 11 {
		case 0:
			return boldFg("#F2F7FF").Render(run)
		case 1:
			return boldFg("#9DB7FF").Render(run)
		}
		return boldFg("#4A5A86").Render(run)
	case settings.HighlightCandle:
		// Smooth noise: ease between a random level per two steps.
		k := phase / 2
		a, b := float64(cellHash(0, k)%100)/99, float64(cellHash(0, k+1)%100)/99
		w := a + (b-a)*float64(phase%2)/2
		return boldFg(blend("#C2571A", "#FFD27A", w)).Render(run)
	case settings.HighlightStardust:
		return perRune(run, func(i int) string {
			switch r := cellHash(start+i, phase/3) % 10; {
			case r == 0:
				return "#FFFFFF"
			case r < 3:
				return "#FFD866"
			}
			return "#8F6FD6"
		})
	case settings.HighlightRipple:
		mid := utf8.RuneCountInString(run) / 2
		return perRune(run, func(i int) string {
			d := math.Abs(float64(i - mid))
			return blend("#0E5A78", "#7DF5FF", (1+math.Sin(2*math.Pi*(d-float64(phase))/10))/2)
		})
	case settings.HighlightBarber:
		stripes := []string{"#FF4D4D", "#FFFFFF", "#4D7CFF"}
		return perRune(run, func(i int) string { return stripes[((start+i-phase)%6+6)%6/2] })
	case settings.HighlightMarquee:
		return perRune(run, func(i int) string {
			if ((start+i-phase/2)%3+3)%3 == 0 {
				return "#FFE08A"
			}
			return "#8A6A1E"
		})
	case settings.HighlightGilded:
		glint := phase%48 - 8
		return perRune(run, func(i int) string {
			d := math.Abs(float64(start + i - glint))
			return blend("#C9962B", "#FFFFFF", math.Max(0, 1-d/3))
		})
	case settings.HighlightScanner:
		return perRune(run, func(i int) string {
			d := math.Abs(float64(start + i - pingPong(phase, 32)))
			return blend("#6B5B95", "#FFFFFF", math.Max(0, 1-d/4))
		})
	case settings.HighlightSparkle:
		return perRune(run, func(i int) string {
			if twinkle(start+i, phase/2) {
				return "#FFFFFF"
			}
			return "#FFC940"
		})
	}
	return hlStyle.Render(run)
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

// boldFgCacheMax bounds boldFgStyles: styles cycle through a few colours per
// Highlight, but a smooth blend can visit many, so the cache starts over
// rather than grow for as long as the Picker is open.
const boldFgCacheMax = 4096

var boldFgStyles = struct {
	sync.Mutex
	byHex map[string]lipgloss.Style
}{byHex: map[string]lipgloss.Style{}}

// boldFg is bold text in colour hex. The style is built once per colour.
func boldFg(hex string) lipgloss.Style {
	boldFgStyles.Lock()
	defer boldFgStyles.Unlock()
	if s, ok := boldFgStyles.byHex[hex]; ok {
		return s
	}
	if len(boldFgStyles.byHex) >= boldFgCacheMax {
		clear(boldFgStyles.byHex)
	}
	s := lipgloss.NewStyle().Foreground(lipgloss.Color(hex)).Bold(true)
	boldFgStyles.byHex[hex] = s
	return s
}

type boldCell struct {
	hex string
	r   rune
}

var boldCells = struct {
	sync.Mutex
	rendered map[boldCell]string
}{rendered: map[boldCell]string{}}

// renderBoldCell is r drawn bold in colour hex. Each distinct cell is
// rendered once, and bounded like boldFgStyles.
func renderBoldCell(hex string, r rune) string {
	key := boldCell{hex, r}
	boldCells.Lock()
	s, ok := boldCells.rendered[key]
	boldCells.Unlock()
	if ok {
		return s
	}
	s = boldFg(hex).Render(string(r))
	boldCells.Lock()
	if len(boldCells.rendered) >= boldFgCacheMax {
		clear(boldCells.rendered)
	}
	boldCells.rendered[key] = s
	boldCells.Unlock()
	return s
}

// perRune renders each rune of run bold in the colour colour(i) gives it.
func perRune(run string, colour func(i int) string) string {
	var out strings.Builder
	for i, r := range []rune(run) {
		out.WriteString(renderBoldCell(colour(i), r))
	}
	return out.String()
}

// radarRamp is the phosphor's glow, from dark to the white-hot sweep.
var radarRamp = []string{"#06200F", "#0E6B2E", "#3DDC84", "#D6FFE4"}

// ramp is the colour at t (0 to 1) along stops, blended between the two
// nearest.
func ramp(stops []string, t float64) string {
	x := clamp01(t) * float64(len(stops)-1)
	i := min(int(x), len(stops)-2)
	return blend(stops[i], stops[i+1], x-float64(i))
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

const (
	shurikenSteel  = "#4FA9F5" // matched characters at rest
	shurikenCycle  = 36        // steps from one throw to the next
	shurikenFlight = 4         // steps the star is in the air
	shurikenGlow   = 18        // steps the flash takes to cool
	shurikenSweep  = 3         // cells a step the underline moves left

	shurikenFlash      = "#FFD9DE" // matched text at the peak of the flash
	shurikenBloodLight = "#B3001B" // background at the peak
	shurikenBloodDark  = "#2A0610" // background as it fades out
	shurikenBlood      = "#E0334C" // the lodged star at the peak
	shurikenAirborne   = "#FFFFFF" // the star in flight

	// shurikenBloodFloor is the flash intensity below which there is no background.
	shurikenBloodFloor = 0.15
)

// shurikenFrames are the star's spinning glyphs, two per step in flight.
var shurikenFrames = []rune("✦✶✷✸✹✸✷✶")

// shurikenLodged is the star once it has landed.
const shurikenLodged = '✶'

// renderShuriken draws a Host name on a row. Matched characters are bold steel
// blue. Every shurikenCycle steps a spinning star flies in from the right and
// lodges one cell past the end of the name; on impact the matched characters
// flash blood red and cool back to blue, and an underline sweeps left along
// them and stays until the next throw. Unmatched characters are never styled.
// room is how many cells the name leaves free; the star is drawn only in a
// cell that is free.
func renderShuriken(rs []rune, marks []bool, room, phase int) string {
	t := phase % shurikenCycle
	landed := t >= shurikenFlight
	// flash is the intensity of the flash: 1 at the impact, 0 once it has cooled or before it.
	flash := 0.0
	if landed {
		flash = math.Max(0, 1-float64(t-shurikenFlight)/shurikenGlow)
	}
	front := len(rs) - 1 - (t-shurikenFlight)*shurikenSweep

	var b strings.Builder
	for j, r := range rs {
		if !marks[j] {
			b.WriteRune(r)
			continue
		}
		s := boldFg(blend(shurikenSteel, shurikenFlash, flash)).Underline(landed && j >= front)
		if flash > shurikenBloodFloor {
			s = s.Background(lipgloss.Color(blend(shurikenBloodDark, shurikenBloodLight, (flash-shurikenBloodFloor)/(1-shurikenBloodFloor))))
		}
		b.WriteString(s.Render(string(r)))
	}

	// The star slows as it lands: 4, 2, 1 and 0 cells from its lodged cell.
	away := 0
	star := boldFg(blend(shurikenSteel, shurikenBlood, flash)).Render(string(shurikenLodged))
	if !landed {
		away = int(math.Round(float64((shurikenFlight-t)*(shurikenFlight-t)) / shurikenFlight))
		star = boldFg(shurikenAirborne).Render(string(shurikenFrames[phase*2%len(shurikenFrames)]))
	}
	if at := 1 + away; at < room {
		b.WriteString(strings.Repeat(" ", at))
		b.WriteString(star)
	}
	return b.String()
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

const (
	spinlineHead  = "#8CFFB0" // the spinner glyph
	spinlineMatch = "#4ADE80" // matched characters the spinner is not on
)

// spinlineFrames are the spinner's glyphs in clockwise order.
var spinlineFrames = []rune("─\\│/")

// renderSpinline draws rs with a bare green spinner glyph bouncing along the
// matched characters only, from the first to the last and back, drawn in place
// of the matched character it is on. A step lasts 1.4 phases (about 112ms) and
// moves the head one match; the glyph follows the head's position, so it turns
// one frame per step: clockwise heading right, counterclockwise heading left.
// Unmatched characters stay plain and are never covered; with no match there
// is no spinner. Matched characters are bold green.
func renderSpinline(rs []rune, marks []bool, phase int) string {
	var matched []int
	for i := range rs {
		if marks[i] {
			matched = append(matched, i)
		}
	}
	at, glyph := -1, ' '
	if len(matched) > 0 {
		pos := pingPong(phase*5/7, max(len(matched)-1, 1))
		at = matched[pos%len(matched)]
		glyph = spinlineFrames[pos%len(spinlineFrames)]
	}
	var b strings.Builder
	for i, r := range rs {
		switch {
		case i == at:
			// Pad to the width of the character it replaces, so a double-width
			// one does not shift the rest of the row.
			b.WriteString(boldFg(spinlineHead).Render(string(glyph)) + strings.Repeat(" ", max(runeCells(r)-1, 0)))
		case marks[i]:
			b.WriteString(boldFg(spinlineMatch).Render(string(r)))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

const (
	blackholeCycle = 96 // steps in one fall
	blackholeSpeed = 4  // steps a phase, so a fall takes 24 phases
	blackholeCross = 30 // the blueshift is complete and the fall has begun
	blackholeTide  = 25 // the tide starts to stretch the run
	blackholeCore  = 75 // everything is gone but one star
	blackholeDark  = 90 // the star is gone

	blackholeBlue   = "#7FB8FF" // matched characters at rest
	blackholeWhite  = "#EAF4FF" // blueshifted as the fall speeds up
	blackholeOrange = "#FF9A3C" // heated as they stretch
	blackholeRed    = "#B01E1E" // redshifted
	blackholeEmber  = "#3A0A0A" // last light
	blackholeDim    = "#222222" // nothing left
)

// blackholeLeft and blackholeRight are the glyphs a cell is drawn with as it
// stretches, from intact to gone. A cell left of the middle is drawn out
// rightward and one right of it leftward, so every tail points at the middle.
var (
	blackholeLeft  = []string{"", "╺", "╾", "╌", "╴", "·", " "}
	blackholeRight = []string{"", "╸", "╼", "╌", "╶", "·", " "}
)

// renderBlackhole draws one matched run as a fall into a black hole, which
// repeats every blackholeCycle/blackholeSpeed phases. The run turns from blue
// to white as it speeds up, then each character is pulled toward the middle of
// the run, ends first: it is drawn out into a line, reddens and goes dark. One
// star is left at the middle, and fades. Width never changes: a stretched
// character is replaced by glyphs of the same cells.
func renderBlackhole(run string, phase int) string {
	t := phase * blackholeSpeed % blackholeCycle
	rs := []rune(run)
	n := len(rs)
	var b strings.Builder
	for i, r := range rs {
		cells := max(runeCells(r), 0)
		x := 0.5
		if n > 1 {
			x = float64(i) / float64(n-1)
		}
		edge := math.Abs(x-0.5) * 2 // 0 in the middle, 1 at the ends

		// How far the tide has pulled this cell apart, 0 to 1. It eases in, and the
		// middle holds out longest.
		sev := 1.0
		if t < blackholeCore {
			k := clamp01(float64(t-blackholeTide) / (blackholeCore - blackholeTide))
			sev = clamp01(k*k*1.7 - (1-edge)*0.4)
		}
		colour := blend(blackholeBlue, blackholeWhite, clamp01(float64(t)/blackholeCross))
		colour = blend(colour, blackholeOrange, clamp01(sev*2))
		colour = blend(colour, blackholeRed, clamp01(sev*2-1))
		colour = blend(colour, blackholeEmber, clamp01(sev*3-2))

		glyphs := blackholeRight
		if float64(i) < float64(n-1)/2 {
			glyphs = blackholeLeft
		}
		g := string(r)
		stretched := int(sev*float64(len(glyphs)-1)) > 0
		if stretched {
			g = strings.Repeat(glyphs[int(sev*float64(len(glyphs)-1))], cells)
		}
		if t >= blackholeCore {
			g, colour = strings.Repeat(" ", cells), blackholeDim
			if i == n/2 && t < blackholeDark {
				g = "✦" + strings.Repeat(" ", max(cells-1, 0))
				colour = blend(blackholeDim, blackholeWhite, 1-float64(t-blackholeCore)/(blackholeDark-blackholeCore))
			}
		}
		if cells == 0 && stretched {
			continue // a combining mark has nothing left to attach to
		}
		b.WriteString(boldFg(colour).Render(g))
	}
	return b.String()
}

func clamp01(x float64) float64 { return math.Max(0, math.Min(1, x)) }

const (
	fadeCycle = 37.5 // phases in one fade: three seconds
	fadeOut   = 0.85 // the share of the cycle spent darkening; the rest brightens again
	fadeWhite = "#FFFFFF"
	fadeFloor = "#222222"
)

// renderFade draws the whole run in one bold colour that slowly darkens from
// white to a dark grey, easing in and out, then brightens again in the last
// part of the cycle.
func renderFade(run string, phase int) string {
	t := math.Mod(float64(phase), fadeCycle) / fadeCycle
	w := smoothstep(t / fadeOut)
	if t > fadeOut {
		w = 1 - smoothstep((t-fadeOut)/(1-fadeOut))
	}
	return boldFg(blend(fadeWhite, fadeFloor, w)).Render(run)
}

// smoothstep eases x, clamped to 0..1, with no slope at either end.
func smoothstep(x float64) float64 {
	x = clamp01(x)
	return x * x * (3 - 2*x)
}

const (
	meltCycle  = 64 // phases from one melt to the next: five seconds at the 80ms phase timer
	meltHold   = 10 // phases the match rests solid before the first character lets go
	meltSpread = 14 // phases between the first character letting go and the last
	meltLen    = 18 // phases one character takes to melt
	meltGone   = 52 // phase the characters start to re-form
	meltForm   = 8  // phases one character takes to re-form
)

// meltRamp is the colours of a melting character: whole, half melted and
// nearly gone.
type meltRamp struct{ solid, half, gone string }

var (
	meltInkRamp = meltRamp{"#EBD9FF", "#A56BFF", "#2A1A5A"}
	dripIceRamp = meltRamp{"#CFEFFF", "#4FB8F0", "#1E4E7A"}
)

// The glyphs a character sinks through, between the character and a blank
// cell. A cell cannot scale a glyph, so each step is a glyph that is shorter
// at the top: a bar that gets lower, or a braille cell that loses its top row
// of dots.
var (
	meltBars = []rune("▇▆▅▄▃▂▁")
	dripDots = []rune("⣿⣶⣤⣀⡀")
)

// meltProgress is how far the character at cell, i-th of n in its run, has
// melted at phase t of the cycle: 0 whole, 1 gone. Characters let go in a
// loose left-to-right order, each with a jitter of its own.
func meltProgress(cell, i, n, t int) float64 {
	jitter := float64(cellHash(cell, 7)%100) / 99
	delay := (0.55*float64(i)/float64(max(n-1, 1)) + 0.45*jitter) * meltSpread
	if t < meltGone {
		return clamp01((float64(t-meltHold) - delay) / meltLen)
	}
	return 1 - clamp01((float64(t-meltGone)-delay*0.3)/meltForm)
}

// renderMelt draws one matched run as each character melting from the top
// down: it sinks through ladder to a blank cell, eased in so it sags and then
// drops, and darkens along ramp. The characters then re-form, rising back up
// the ladder. Width never changes: a character that is not one cell wide goes
// blank in one step, in the cells it had.
func renderMelt(run string, start, phase int, ramp meltRamp, ladder []rune) string {
	t := phase % meltCycle
	rs := []rune(run)
	stages := len(ladder) + 2 // the character, the ladder, a blank cell
	var b strings.Builder
	for i, r := range rs {
		p := meltProgress(start+i, i, len(rs), t)
		p *= p
		colour := blend(ramp.solid, ramp.half, clamp01(p*2))
		colour = blend(colour, ramp.gone, clamp01(p*2-1))
		cells := max(runeCells(r), 0)
		switch idx := min(int(p*float64(stages)), stages-1); {
		case r == ' ' || cells != 1:
			if p < 0.5 || r == ' ' {
				b.WriteString(renderBoldCell(colour, r))
			} else {
				b.WriteString(strings.Repeat(" ", cells))
			}
		case idx == 0:
			b.WriteString(renderBoldCell(colour, r))
		case idx == stages-1:
			b.WriteString(renderBoldCell(colour, ' '))
		default:
			b.WriteString(renderBoldCell(colour, ladder[idx-1]))
		}
	}
	return b.String()
}

const (
	pacmanGhost  = "#FF4D4D" // the ghost and the wake behind it
	pacmanYellow = "#FFD866" // Pac-Man and the wake behind him

	pacmanStepPhases = 2 // phases a cell: 160ms at the 80ms phase timer
	pacmanLag        = 5 // steps after the ghost that Pac-Man enters
	pacmanWake       = 4 // cells behind a glyph that glow and cool
)

// The chase's glyphs, all one cell wide: Pac-Man's mouth stays open and he
// faces the way he goes.
const (
	pacmanRight = "ᗧ"
	pacmanLeft  = "ᗤ"
	ghostGlyph  = "ᗣ"
)

// renderPacman draws rs, a Host name, with a red ghost crossing the matched
// characters only, from the first to the last, one match a step, and Pac-Man
// crossing the same way pacmanLag steps behind it, his mouth always open and
// facing the way he goes. The next pass runs the other way. The matches behind
// each glyph glow red or yellow and cool back to steel blue over pacmanWake
// matches; the glyphs replace the matched characters they stand on, so the
// width never changes. Unmatched characters stay plain and are never covered,
// and with no match there is no chase. Matched characters are bold steel blue.
func renderPacman(rs []rune, marks []bool, phase int) string {
	// at[i] is rune i's place among the matched characters, or -1.
	at := make([]int, len(rs))
	n := 0
	for i := range rs {
		at[i] = -1
		if marks[i] {
			at[i] = n
			n++
		}
	}
	if n == 0 {
		return string(rs)
	}
	// One pass: the ghost crosses in n steps, Pac-Man enters pacmanLag steps
	// behind it, and his wake takes pacmanWake more to cool; the extra step
	// leaves the row plain before the next pass starts.
	period := n + pacmanLag + pacmanWake + 1
	step := phase / pacmanStepPhases
	pass, t := step/period, step%period
	dir := 1
	if pass%2 == 1 {
		dir = -1
	}
	place := func(k int) int {
		if dir > 0 {
			return k
		}
		return n - 1 - k
	}
	// The glyphs' places run on past the far end so a wake finishes cooling.
	ghostAt, pacAt := place(t), place(t-pacmanLag)
	pacOn := t >= pacmanLag
	pacGlyph := pacmanRight
	if dir < 0 {
		pacGlyph = pacmanLeft
	}
	var b strings.Builder
	for i, r := range rs {
		if at[i] < 0 {
			b.WriteRune(r)
			continue
		}
		ghostBehind, pacBehind := (ghostAt-at[i])*dir, (pacAt-at[i])*dir
		inGhost := ghostBehind > 0 && ghostBehind <= pacmanWake
		inPac := pacOn && pacBehind > 0 && pacBehind <= pacmanWake
		// A glyph pads to the width of the character it replaces, so a
		// double-width one does not shift the rest of the row.
		pad := func() string { return strings.Repeat(" ", max(runeCells(r)-1, 0)) }
		// A glyph beats any wake, Pac-Man beats the ghost, and the fresher
		// wake beats the older.
		switch {
		case pacOn && at[i] == pacAt:
			b.WriteString(boldFg(pacmanYellow).Render(pacGlyph) + pad())
		case at[i] == ghostAt:
			b.WriteString(boldFg(pacmanGhost).Render(ghostGlyph) + pad())
		case inPac && (!inGhost || pacBehind <= ghostBehind):
			b.WriteString(boldFg(blend(pacmanYellow, shurikenSteel, float64(pacBehind-1)/pacmanWake)).Render(string(r)))
		case inGhost:
			b.WriteString(boldFg(blend(pacmanGhost, shurikenSteel, float64(ghostBehind-1)/pacmanWake)).Render(string(r)))
		default:
			b.WriteString(boldFg(shurikenSteel).Render(string(r)))
		}
	}
	return b.String()
}
