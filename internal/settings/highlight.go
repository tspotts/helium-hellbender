package settings

// Highlight is how the Picker draws the Highlight: the characters of a Host
// list row or Source tile that matched the Query. The module names the
// styles; the Picker owns how each is drawn.
type Highlight int

// The Highlight styles, each commented below. The values are not the docs
// order (see highlightOrder): HighlightUnderline must stay the zero value, which
// is the default.
const (
	// HighlightUnderline is bold and underlined, which survives terminals and
	// themes where colour does not.
	HighlightUnderline Highlight = iota
	HighlightAmber               // amber, bold, underlined
	HighlightPill                // dark text on a yellow background
	HighlightOrchid              // pink text on a dim purple background
	HighlightCyan                // cyan, bold, underlined
	HighlightSunset              // gradient: purple, pink, orange, yellow
	HighlightAurora              // gradient: green, teal, blue, violet
	HighlightOcean               // gradient: deep blue, cyan, seafoam
	HighlightEmber               // gradient: red, orange, gold
	HighlightShimmer             // HighlightSunset, sweeping along the text
	HighlightRainbow             // animated: every hue, sweeping along the text
	HighlightTide                // HighlightOcean, sweeping along the text
	HighlightBorealis            // HighlightAurora, sweeping along the text
	HighlightLava                // HighlightEmber, sweeping the other way
	HighlightPulse               // animated: the match breathes between dim violet and gold
	HighlightScanner             // animated: a white spotlight sweeps back and forth
	HighlightSparkle             // animated: amber with characters twinkling white
	HighlightMatrix              // animated: green characters flickering like falling code
	HighlightFire                // animated: every character flickers between red and gold
	HighlightDisco               // animated: every character jumps to a new hue, slowly
	HighlightHeartbeat           // animated: the match beats twice, then rests
	HighlightGlitch              // animated: cyan, with cells glitching magenta and white
	HighlightNeon                // animated: a pink sign that now and then flickers out
	HighlightComet               // animated: a white-hot head with a fading tail, looping
	HighlightFrost               // animated: icy blue shimmer with white sparkles
	HighlightWave                // animated: a travelling swell of brightness
	HighlightPlasma              // animated: drifting interference of two sine waves, in every hue
	HighlightLightning           // animated: dim storm blue with sudden white flashes
	HighlightCandle              // animated: a warm glow that wavers smoothly
	HighlightStardust            // animated: violet with gold and white stars
	HighlightRipple              // animated: rings of light spreading from the middle of the match
	HighlightBarber              // animated: red, white and blue stripes rolling along
	HighlightMarquee             // animated: chaser lights running along the text
	HighlightSynthwave           // animated: pink, purple and blue, sweeping along the text
	HighlightToxic               // animated: lime, green and violet, sweeping along the text
	HighlightGilded              // animated: gold with a white glint that sweeps past now and then
	HighlightCursor              // animated: a deep green block cursor bouncing along the matched text
	HighlightShuriken            // animated: a star lodges past the Host name, the match flashes blood red and an underline sweeps along it
	HighlightSpinline            // animated: a green ─ \ │ / spinner bouncing along the matched text, turning as it goes
	HighlightBlackhole           // animated: the match is pulled apart toward its middle, redshifts, goes dark and leaves one star
	HighlightFade                // animated: the match slowly darkens from white to dark grey, then brightens again
	HighlightPacman              // animated: Pac-Man chases a red ghost across the match, both leaving a glowing wake
	HighlightMelt                // animated: each matched character sinks into a shrinking bar, top first, until it is gone, then re-forms
	HighlightDrip                // animated: each matched character drips away in braille dots, top rows first, until it is gone, then re-forms
	HighlightRadar               // animated: a green phosphor sweep passes over the match and fades behind it
	HighlightCrt                 // animated: teal-white scan bands roll over the match with a slight flicker
	HighlightDecrypt             // animated: the match scrambles in random symbols, then decrypts into a sunset gradient
	HighlightVhstape             // animated: the match tears and rewinds like a worn VHS tape, then settles pink, violet and cyan
	HighlightUnstable            // animated: the match shakes itself apart and snaps back together, settling red, orange and cream
	HighlightSweep               // animated: a bright edge sweeps over the match and leaves blue, ice and white behind

	// Set apart so the longer name does not realign the comments above.
	HighlightBinarypath // animated: streams of red 0s and 1s build the match, then it settles red, pink and pale

	// highlightCount ends the list; it is not a Highlight.
	highlightCount
)

// DefaultHighlight is the Highlight when picker_highlight is not set.
const DefaultHighlight = HighlightUnderline

// highlightNames are the picker_highlight names, indexed by Highlight.
var highlightNames = [highlightCount]string{
	HighlightUnderline: "underline",
	HighlightAmber:     "amber",
	HighlightPill:      "pill",
	HighlightOrchid:    "orchid",
	HighlightCyan:      "cyan",
	HighlightSunset:    "sunset",
	HighlightAurora:    "aurora",
	HighlightOcean:     "ocean",
	HighlightEmber:     "ember",
	HighlightShimmer:   "shimmer",
	HighlightRainbow:   "rainbow",
	HighlightTide:      "tide",
	HighlightBorealis:  "borealis",
	HighlightLava:      "lava",
	HighlightPulse:     "pulse",
	HighlightScanner:   "scanner",
	HighlightSparkle:   "sparkle",
	HighlightMatrix:    "matrix",
	HighlightFire:      "fire",
	HighlightDisco:     "disco",
	HighlightHeartbeat: "heartbeat",
	HighlightGlitch:    "glitch",
	HighlightNeon:      "neon",
	HighlightComet:     "comet",
	HighlightFrost:     "frost",
	HighlightWave:      "wave",
	HighlightPlasma:    "plasma",
	HighlightLightning: "lightning",
	HighlightCandle:    "candle",
	HighlightStardust:  "stardust",
	HighlightRipple:    "ripple",
	HighlightBarber:    "barber",
	HighlightMarquee:   "marquee",
	HighlightSynthwave: "synthwave",
	HighlightToxic:     "toxic",
	HighlightGilded:    "gilded",
	HighlightCursor:    "cursor",
	HighlightShuriken:  "shuriken",
	HighlightSpinline:  "spinline",
	HighlightBlackhole: "blackhole",
	HighlightFade:      "fade",
	HighlightPacman:    "pacman",
	HighlightMelt:      "melt",
	HighlightDrip:      "drip",
	HighlightRadar:     "radar",
	HighlightCrt:       "crt",
	HighlightDecrypt:   "decrypt",
	HighlightVhstape:   "vhstape",
	HighlightUnstable:  "unstable",
	HighlightSweep:     "sweep",

	HighlightBinarypath: "binarypath",
}

// String is the Highlight's picker_highlight name; empty for a value that is not a Highlight.
func (h Highlight) String() string {
	if h < 0 || h >= highlightCount {
		return ""
	}
	return highlightNames[h]
}

// highlightOrder is the docs order of the Highlights, which is also the order
// the Theme modal cycles through: the static styles, then the animated ones,
// each group alphabetical. picker.Animated says which group a style is in, and
// a test there keeps this list in step with it.
var highlightOrder = [highlightCount]Highlight{
	// static
	HighlightAmber, HighlightAurora, HighlightCyan, HighlightEmber, HighlightOcean,
	HighlightOrchid, HighlightPill, HighlightSunset, HighlightUnderline,
	// animated
	HighlightBarber, HighlightBinarypath, HighlightBlackhole, HighlightBorealis, HighlightCandle, HighlightComet,
	HighlightCrt, HighlightCursor, HighlightDecrypt, HighlightDisco, HighlightDrip,
	HighlightFade, HighlightFire, HighlightFrost, HighlightGilded, HighlightGlitch,
	HighlightHeartbeat, HighlightLava, HighlightLightning, HighlightMarquee, HighlightMatrix,
	HighlightMelt, HighlightNeon, HighlightPacman, HighlightPlasma, HighlightPulse,
	HighlightRadar, HighlightRainbow, HighlightRipple, HighlightScanner, HighlightShimmer,
	HighlightShuriken, HighlightSparkle, HighlightSpinline, HighlightStardust, HighlightSweep,
	HighlightSynthwave, HighlightTide, HighlightToxic, HighlightUnstable, HighlightVhstape,
	HighlightWave,
}

// HighlightNames are the valid picker_highlight values, in docs order.
func HighlightNames() []string {
	names := make([]string, len(highlightOrder))
	for i, h := range highlightOrder {
		names[i] = highlightNames[h]
	}
	return names
}

// ParseHighlight resolves a picker_highlight name.
func ParseHighlight(name string) (Highlight, error) {
	for h, n := range highlightNames {
		if n == name {
			return Highlight(h), nil
		}
	}
	return DefaultHighlight, unknown("picker_highlight", "style", name, HighlightNames())
}
