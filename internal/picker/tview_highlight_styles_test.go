package picker

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// coloured lists the runs of cells that are not drawn in tview's plain white on
// black with no attributes: the foreground and background colour and the text
// attributes of each, in reading order. It is how a golden shows a Highlight
// style, whose whole point is colour.
func (s *tviewSession) coloured() string {
	cs, w, h := s.sim.snapshot()
	var out strings.Builder
	for y := range h {
		for x := 0; x < w; {
			describe := func(x int) string {
				fg, bg, _ := cs[y*w+x].Style.Decompose()
				attrs := attrsOf(cs[y*w+x].Style)
				var parts []string
				// tview draws plain text white on black: that is not a style.
				if fg.Valid() && (fg.Hex() != 0xffffff || attrs != 0) {
					parts = append(parts, fmt.Sprintf("fg #%06x", fg.Hex()))
				}
				if bg.Valid() && bg.Hex() != 0 {
					parts = append(parts, fmt.Sprintf("bg #%06x", bg.Hex()))
				}
				for _, n := range []struct {
					flag tcell.AttrMask
					name string
				}{{tcell.AttrBold, "bold"}, {tcell.AttrUnderline, "underline"}, {tcell.AttrReverse, "reverse"}} {
					if attrs&n.flag != 0 {
						parts = append(parts, n.name)
					}
				}
				return strings.Join(parts, " ")
			}
			d := describe(x)
			end := x + 1
			for end < w && describe(end) == d {
				end++
			}
			if d != "" {
				fmt.Fprintf(&out, "row %d cols %d-%d: %s\n", y, x, end-1, d)
			}
			x = end
		}
	}
	return out.String()
}

func allHighlightStyles(t *testing.T) []settings.Highlight {
	t.Helper()
	var styles []settings.Highlight
	for _, name := range settings.HighlightNames() {
		hs, err := settings.ParseHighlight(name)
		if err != nil {
			t.Fatal(err)
		}
		styles = append(styles, hs)
	}
	return styles
}

func styledModel(h model.Host, query string, hs settings.Highlight, phase int) Model {
	m := hostModel(h, query)
	m.Options.Highlight = hs
	m.Phase = phase
	return m
}

// Every Highlight style is drawn by the tview Picker, at the Phases the
// existing goldens frame an animated style at.
func TestTviewGoldenHighlightStyles(t *testing.T) {
	for _, hs := range allHighlightStyles(t) {
		phases := []int{0}
		if Animated(hs) {
			phases = goldenPhases
		}
		t.Run(hs.String(), func(t *testing.T) {
			var b strings.Builder
			b.WriteString("# Golden frames of the tview Picker's Highlight style, generated from our own screen, not a recording of an external tool.\n" +
				"# Rune grid, then the runs of cells with a colour or attribute set. Regenerate: go test ./internal/picker -run Golden -update\n")
			for _, phase := range phases {
				s := startTviewAnimated(t, styledModel(highlightHost(), "web role:front", hs, phase), 100, 12, time.Hour)
				fmt.Fprintf(&b, "== phase %d ==\n%s\n-- colours --\n%s", phase, s.screen(), s.coloured())
			}
			checkGolden(t, "tview-highlight-style-"+hs.String()+".txt", b.String())
		})
	}
}

// A static style has nothing to animate, so nothing redraws the screen on a
// timer: only a key press or the Caret's blink does.
func TestTviewStaticHighlightDoesNotRedrawOnATimer(t *testing.T) {
	s := startTviewAnimated(t, styledModel(highlightHost(), "web", settings.HighlightAmber, 0), 100, 12, 5*time.Millisecond)
	time.Sleep(50 * time.Millisecond) // let the first frames settle
	before := s.sim.shows.Load()
	time.Sleep(400 * time.Millisecond)
	if n := s.sim.shows.Load() - before; n != 0 {
		t.Errorf("a static style redrew %d times in 400ms with nothing to do", n)
	}
}

// An animated style advances one Phase every shimmerEvery, as it does today.
func TestTviewAnimatedHighlightTicksAtTheShimmerPeriod(t *testing.T) {
	s := startTview(t, styledModel(highlightHost(), "web", settings.HighlightPlasma, 0), 100, 12)
	time.Sleep(50 * time.Millisecond)
	before := s.sim.shows.Load()
	time.Sleep(time.Second)
	n := s.sim.shows.Load() - before
	want := float64(time.Second) / float64(shimmerEvery) // 12.5 Phases a second
	if float64(n) < want*0.5 || float64(n) > want*1.5 {
		t.Errorf("an animated style drew %d frames in a second, want about %.1f", n, want)
	}
}

func TestTviewAnimatedHighlightChangesColoursFromOnePhaseToTheNext(t *testing.T) {
	s := startTviewAnimated(t, styledModel(highlightHost(), "web", settings.HighlightPlasma, 0), 100, 12, 20*time.Millisecond)
	first := s.coloured()
	deadline := time.Now().Add(3 * time.Second)
	for s.coloured() == first {
		if time.Now().After(deadline) {
			t.Fatalf("colours never changed from:\n%s", first)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Text is drawn as it is whatever the style: a name that looks like a tview
// colour tag is not read as one.
func TestTviewColourStylesDoNotReadBracketsInANameAsTags(t *testing.T) {
	h := model.Host{Name: "web[red]x.example.com"}
	for _, hs := range []settings.Highlight{settings.HighlightAmber, settings.HighlightPlasma, settings.HighlightCursor} {
		s := startTviewAnimated(t, styledModel(h, "web", hs, 3), 100, 12, time.Hour)
		if !strings.Contains(s.screen(), "web[red]x.example.com") {
			t.Errorf("%v: name is not drawn as it is:\n%s", hs, s.screen())
		}
	}
}

// Shuriken draws its star in the cells the name leaves free; it lodges one
// cell past the end of the name once it has landed.
func TestTviewShurikenStarLodgesPastTheEndOfTheName(t *testing.T) {
	s := startTviewAnimated(t, styledModel(highlightHost(), "web", settings.HighlightShuriken, shurikenFlight+1), 100, 12, time.Hour)
	if !strings.Contains(s.screen(), "web-01.example.com ✶") {
		t.Errorf("no lodged star after the name:\n%s", s.screen())
	}
}

// ansiToTview knows only the escape sequences the Highlight styles use. If a
// style began to use another (faint, italic, a 16-colour code), the tview
// Picker would drop it silently, so every style at every golden Phase is
// checked to use nothing else.
func TestTviewConvertsEverySGRCodeTheHighlightStylesEmit(t *testing.T) {
	handled := map[string]bool{"": true, "0": true, "1": true, "22": true, "4": true, "24": true, "39": true, "49": true}
	rs, marks := []rune("web-01.example.com"), make([]bool, len("web-01.example.com"))
	for i := range 6 {
		marks[i] = true
	}
	for _, hs := range allHighlightStyles(t) {
		for _, phase := range goldenPhases {
			out := drawRuns(rs, marks, false, hs, phase)
			for _, m := range sgrPattern.FindAllStringSubmatch(out, -1) {
				params := strings.Split(m[1], ";")
				for i := 0; i < len(params); i++ {
					switch p := params[i]; {
					case p == "38" || p == "48":
						_, used := sgrColour(params[i+1:])
						i += used
					case !handled[p]:
						t.Errorf("%v phase %d emits SGR code %q, which the tview Picker does not draw", hs, phase, p)
					}
				}
			}
			if left := sgrPattern.ReplaceAllString(out, ""); strings.Contains(left, "\x1b") {
				t.Errorf("%v phase %d emits an escape sequence that is not SGR: %q", hs, phase, out)
			}
		}
	}
}
