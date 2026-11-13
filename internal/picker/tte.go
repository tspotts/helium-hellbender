package picker

import (
	"fmt"
	"hash/fnv"
	"strings"
	"sync"
	"unicode/utf8"

	"charm.land/lipgloss/v2"
	"github.com/Gaurav-Gosain/tuiffects"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// The tuiffects Highlights play an effect from Terminal Text Effects over a
// matched run. An effect is a simulation that remembers its last frame, which
// renderHighlight (a function of the style, the run and the Phase) cannot, so
// the simulations live in a cache behind it. A run is drawn at a Phase by
// advancing its simulation up to that Phase: a repeat draw at the same Phase
// returns the frame already drawn, and a Phase that went backwards starts the
// simulation again from the same seed, so the first frame of a run is always
// the same.
const (
	// tteFramesPerPhase is how many tuiffects frames one Phase (80ms) plays: the
	// effects are written for 60fps, which is five frames in 80ms.
	tteFramesPerPhase       = 5
	tteMatrixFramesPerPhase = 4
	// tteDecryptFramesPerPhase plays decrypt in about four seconds, where five
	// took six to eleven.
	tteDecryptFramesPerPhase = 13
	// tteHoldPhases is how long a finished effect shows its settled text before
	// it plays again.
	tteHoldPhases = 10
	// tteDecryptHoldPhases keeps the revealed match on screen for about two
	// seconds: decrypt is fast now, and the match is what the user came to read.
	tteDecryptHoldPhases = 25
	// tteRows is the height of the canvas an effect plays on. The run is drawn
	// on one line, so every row of the canvas is laid onto it.
	tteRows = 3
	// tteGapMax is the longest stretch of Phases a simulation catches up on; a
	// run that was not drawn for longer starts again instead.
	tteGapMax = 64
	// tteCacheMax bounds the simulations kept: every Query that matches a new run
	// text adds one. The cache is emptied when it is full.
	tteCacheMax = 1024

	tteDim = "#8A8F98" // a cell the effect has not drawn yet: the run's own text, dim
)

// tteSim is one effect playing over one run.
type tteSim struct {
	engine *tuiffects.Engine
	effect tuiffects.Effect
	live   bool   // the effect has more frames
	phase  int    // the Phase the engine is advanced to
	hold   int    // Phases the settled text has been shown
	cycle  uint64 // times the effect has played again, which reseeds it
	out    string // the frame at phase
}

type tteKey struct {
	style settings.Highlight
	salt  uint64
	run   string
}

var tteSims = struct {
	sync.Mutex
	byKey map[tteKey]*tteSim
}{byKey: map[tteKey]*tteSim{}}

// renderTTE draws run at phase with the tuiffects effect of style s. A run with
// a character that is not one cell wide is drawn in the plain highlight: the
// canvas is one column per byte. salt tells apart rows that match the same text
// (see tteSalt), so each plays its own glyphs.
func renderTTE(s settings.Highlight, run string, phase int, salt uint64) string {
	if len(run) != utf8.RuneCountInString(run) {
		return hlStyle.Render(run)
	}
	key := tteKey{s, salt, run}
	tteSims.Lock()
	defer tteSims.Unlock()
	sim := tteSims.byKey[key]
	switch {
	case sim == nil:
		if len(tteSims.byKey) >= tteCacheMax {
			clear(tteSims.byKey)
		}
		sim = newTTESim(key, 0, phase)
		tteSims.byKey[key] = sim
	case phase < sim.phase || phase-sim.phase > tteGapMax:
		sim = newTTESim(key, 0, phase)
		tteSims.byKey[key] = sim
	}
	for sim.phase < phase {
		sim.step(key)
	}
	return sim.out
}

// framesPerPhase is how many frames of style s's effect one Phase plays. Matrix
// runs a little slower than the rest: at five it is over in a second and a half.
func framesPerPhase(s settings.Highlight) int {
	switch s {
	case settings.HighlightMatrix:
		return tteMatrixFramesPerPhase
	case settings.HighlightDecrypt:
		return tteDecryptFramesPerPhase
	}
	return tteFramesPerPhase
}

// holdPhases is how many Phases style s's settled text is shown before the
// effect plays again.
func holdPhases(s settings.Highlight) int {
	if s == settings.HighlightDecrypt {
		return tteDecryptHoldPhases
	}
	return tteHoldPhases
}

// isTTE reports whether s is played by a tuiffects effect.
func isTTE(s settings.Highlight) bool {
	switch s {
	case settings.HighlightDecrypt, settings.HighlightVhstape, settings.HighlightUnstable,
		settings.HighlightSweep, settings.HighlightMatrix, settings.HighlightBinarypath:
		return true
	}
	return false
}

// tteSalt is the salt of the row whose text is rs: renderHighlight sees only a
// matched run, so without it every row that matches "web" would play the same
// glyphs.
func tteSalt(rs []rune) uint64 {
	h := fnv.New64a()
	h.Write([]byte(string(rs)))
	return h.Sum64()
}

// newTTESim starts the effect of key.style over key.run, on its cycle'th play,
// at phase.
func newTTESim(key tteKey, cycle uint64, phase int) *tteSim {
	term := tuiffects.NewTerminalFromText(key.run, tuiffects.TerminalConfig{
		Width: len(key.run), Height: tteRows, AnchorText: tuiffects.AnchorC,
	})
	h := fnv.New64a()
	fmt.Fprintf(h, "%d/%d/%s", key.style, key.salt, key.run)
	e := tuiffects.NewEngine(term, tuiffects.NewRng(h.Sum64()+cycle))
	fx := tteEffect(key.style)
	sim := &tteSim{engine: e, effect: fx, live: fx.Build(e) == nil, phase: phase, cycle: cycle}
	sim.out = drawTTE(e, key.run)
	return sim
}

// step moves the simulation on one Phase.
func (t *tteSim) step(key tteKey) {
	if !t.live {
		if t.hold++; t.hold > holdPhases(key.style) {
			*t = *newTTESim(key, t.cycle+1, t.phase+1)
			return
		}
	} else {
		for range framesPerPhase(key.style) {
			if !t.effect.Advance(t.engine) {
				t.live = false
				break
			}
		}
	}
	t.phase++
	t.out = drawTTE(t.engine, key.run)
}

// drawTTE lays the rows of the engine's frame onto one line the width of run.
// A cell no row draws is the run's own character, dim.
func drawTTE(e *tuiffects.Engine, run string) string {
	cells := make([]*tuiffects.CharacterVisual, len(run))
	for _, line := range e.FrameRows() {
		for x, v := range line {
			if x < len(cells) && v != nil && strings.TrimSpace(v.Symbol) != "" {
				cells[x] = v
			}
		}
	}
	var b strings.Builder
	for x, v := range cells {
		if v == nil {
			b.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color(tteDim)).Render(run[x : x+1]))
			continue
		}
		st := lipgloss.NewStyle().Bold(v.Bold).Italic(v.Italic).Underline(v.Underline)
		if v.Colors.HasFg {
			st = st.Foreground(lipgloss.Color(tteHex(v.Colors.Fg)))
		}
		if v.Colors.HasBg {
			st = st.Background(lipgloss.Color(tteHex(v.Colors.Bg)))
		}
		b.WriteString(st.Render(v.Symbol))
	}
	return b.String()
}

func tteHex(c tuiffects.Color) string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }

// Each effect settles on its own palette, so no two read as the same blend of
// colours: decrypt keeps the house sunset, the rest each get their own. The
// gradients run along the row; the effects' default runs down it, which on a
// one-line run is one flat colour.
var (
	tteSunset   = ttePalette("C792EA", "FF8F6B", "FFD866")
	tteVhs      = ttePalette("FF3EA5", "B06BFF", "38E8FF")
	tteUnstable = ttePalette("FF4D4D", "FF9A1F", "FFF1A8")
	tteSweep    = ttePalette("4D7CFF", "8FD3FF", "FFFFFF")
	tteMatrix   = ttePalette("1F8F3A", "3DDC84", "D6FFE4")

	tteBinarypath = ttePalette("FF4D4D", "FF8F8F", "FFD6D6")
	// tteBinaryDigits are the 0s and 1s streaming over the run, dark to light.
	tteBinaryDigits = ttePalette("4A0E0E", "9A1F1F", "E03B3B", "FF8F8F")

	tteGradientSteps = []int{12, 12}
)

func ttePalette(hexes ...string) []tuiffects.Color {
	out := make([]tuiffects.Color, len(hexes))
	for i, h := range hexes {
		out[i] = tuiffects.MustParseColor(h)
	}
	return out
}

// tteEffect is a new effect for style s, which must be one of the tuiffects
// Highlights.
func tteEffect(s settings.Highlight) tuiffects.Effect {
	switch s {
	case settings.HighlightDecrypt:
		c := tuiffects.DefaultDecryptConfig()
		c.FinalGradientStops, c.FinalGradientSteps, c.FinalGradientDirection = tteSunset, tteGradientSteps, tuiffects.Horizontal
		return tuiffects.NewDecrypt(c)
	case settings.HighlightVhstape:
		c := tuiffects.DefaultVhsTapeConfig()
		c.FinalGradientStops, c.FinalGradientSteps, c.FinalGradientDirection = tteVhs, tteGradientSteps, tuiffects.Horizontal
		return tuiffects.NewVhsTape(c)
	case settings.HighlightUnstable:
		c := tuiffects.DefaultUnstableConfig()
		c.FinalGradientStops, c.FinalGradientSteps, c.FinalGradientDirection = tteUnstable, tteGradientSteps, tuiffects.Horizontal
		return tuiffects.NewUnstable(c)
	case settings.HighlightSweep:
		c := tuiffects.DefaultSweepConfig()
		c.FinalGradientStops, c.FinalGradientSteps, c.FinalGradientDirection = tteSweep, tteGradientSteps, tuiffects.Horizontal
		return tuiffects.NewSweep(c)
	case settings.HighlightMatrix:
		// Upstream rains for 15s over a full screen. A run has three rows and a few
		// columns to fill, so every delay is cut to land in about a second and a half.
		c := tuiffects.DefaultMatrixConfig()
		c.RainTime = 1
		c.RainFallDelayLow, c.RainFallDelayHigh = 1, 3
		c.RainColumnDelayLow, c.RainColumnDelayHigh = 0, 1
		c.ResolveDelay = 1
		c.FinalGradientStops, c.FinalGradientSteps, c.FinalGradientDirection = tteMatrix, tteGradientSteps, tuiffects.Horizontal
		return tuiffects.NewMatrix(c)
	case settings.HighlightBinarypath:
		// Upstream builds max(1, 0.08*groups) groups at once, which on a run of a few
		// characters is one: the characters take turns. One group per character builds
		// them all together, at half upstream's speed.
		c := tuiffects.DefaultBinaryPathConfig()
		c.ActiveBinaryGroups, c.MovementSpeed = 1, 0.5
		c.BinaryColors = tteBinaryDigits
		c.FinalGradientStops, c.FinalGradientSteps, c.FinalGradientDirection = tteBinarypath, tteGradientSteps, tuiffects.Horizontal
		return tuiffects.NewBinaryPath(c)
	}
	panic("picker: " + s.String() + " is not a tuiffects Highlight")
}
