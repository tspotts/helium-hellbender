package picker

import (
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// cell is one drawn rune with the styling in force on it.
type cell struct {
	r         rune
	bold      bool
	underline bool
	fg, bg    string // "#RRGGBB", or "" for the terminal default
}

// decode reads a string drawn with true colour into its cells, so a test can
// assert what the admin sees without depending on the order lipgloss writes
// its escape codes in.
func decode(t *testing.T, s string) []cell {
	t.Helper()
	var out []cell
	var cur cell
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if rs[i] != '\x1b' {
			c := cur
			c.r = rs[i]
			out = append(out, c)
			continue
		}
		j := i + 2 // past ESC [
		for j < len(rs) && rs[j] != 'm' {
			j++
		}
		if i+1 >= len(rs) || rs[i+1] != '[' || j >= len(rs) {
			t.Fatalf("unterminated escape in %q", s)
		}
		params := strings.Split(string(rs[i+2:j]), ";")
		for k := 0; k < len(params); k++ {
			switch params[k] {
			case "", "0":
				cur = cell{}
			case "1":
				cur.bold = true
			case "4":
				cur.underline = true
			case "38", "48":
				if k+4 >= len(params) || params[k+1] != "2" {
					t.Fatalf("unsupported colour in %q", s)
				}
				hex := "#" + hex2(t, params[k+2]) + hex2(t, params[k+3]) + hex2(t, params[k+4])
				if params[k] == "38" {
					cur.fg = hex
				} else {
					cur.bg = hex
				}
				k += 4
			default:
				t.Fatalf("unexpected SGR %q in %q", params[k], s)
			}
		}
		i = j
	}
	return out
}

func hex2(t *testing.T, dec string) string {
	t.Helper()
	n, err := strconv.Atoi(dec)
	if err != nil || n < 0 || n > 255 {
		t.Fatalf("not a colour component: %q", dec)
	}
	return strings.ToUpper(strconv.FormatInt(int64(n)+256, 16)[1:])
}

func TestShurikenInATileIsBoldBlueAndUnderlinedAtEveryPhase(t *testing.T) {
	withColor(t)
	marks := []bool{false, true, true, false, true, true}
	want := highlight("web-01", marks, 6, settings.HighlightShuriken, 0)
	for phase := 1; phase < 72; phase++ {
		if got := highlight("web-01", marks, 6, settings.HighlightShuriken, phase); got != want {
			t.Fatalf("phase %d drew %q, phase 0 drew %q: a tile must not animate", phase, got, want)
		}
	}
	for i, c := range decode(t, want) {
		if marks[i] {
			if !c.bold || !c.underline || c.fg != "#4FA9F5" || c.bg != "" {
				t.Errorf("matched cell %d (%q) = %+v, want bold underlined #4FA9F5", i, c.r, c)
			}
		} else if c != (cell{r: c.r}) {
			t.Errorf("unmatched cell %d (%q) is styled: %+v", i, c.r, c)
		}
	}
}

// near reports whether two "#RRGGBB" colours are within one unit on every
// channel: the shared blend truncates toward zero where the spec's arithmetic
// rounds, so a blend can land one unit off an exact spec value.
func near(t *testing.T, got, want string) bool {
	t.Helper()
	if len(got) != 7 || len(want) != 7 {
		return got == want
	}
	for k := 1; k < 7; k += 2 {
		g, err1 := strconv.ParseInt(got[k:k+2], 16, 0)
		w, err2 := strconv.ParseInt(want[k:k+2], 16, 0)
		if err1 != nil || err2 != nil || g-w > 1 || w-g > 1 {
			return false
		}
	}
	return true
}

// A Host name with its matches (web, prod), and one whose last rune is unmatched.
var (
	shortName  = "web-01"
	shortMarks = []bool{false, true, true, false, true, true}
	longName   = "web-prod-01"
	longMarks  = []bool{true, true, true, false, true, true, true, true, false, false, false}
)

func shurikenRow(t *testing.T, name string, marks []bool, width, phase int) []cell {
	t.Helper()
	return decode(t, highlightRow(name, marks, width, settings.HighlightShuriken, phase))
}

func plain(c cell) bool { return c == cell{r: c.r} }

func TestShurikenFliesInFromTheRightAndDecelerates(t *testing.T) {
	withColor(t)
	// The star is airborne for steps 0 to 3. It lodges one blank cell past the
	// name; its distance from there is 4, 2, 1, 0 cells.
	for _, c := range []struct {
		phase, away int
		glyph       rune
	}{{0, 4, '✦'}, {1, 2, '✷'}, {2, 1, '✹'}, {3, 0, '✷'}} {
		cells := shurikenRow(t, shortName, shortMarks, 20, c.phase)
		n := len([]rune(shortName))
		if len(cells) != n+2+c.away {
			t.Fatalf("phase %d: %d cells, want %d (name, a blank, %d cells of flight, the star)", c.phase, len(cells), n+2+c.away, c.away)
		}
		for i, cl := range cells[:n] {
			if shortMarks[i] {
				if !cl.bold || cl.underline || cl.fg != "#4FA9F5" || cl.bg != "" {
					t.Errorf("phase %d: matched cell %d = %+v, want bold #4FA9F5 with no underline or background", c.phase, i, cl)
				}
			} else if !plain(cl) {
				t.Errorf("phase %d: unmatched cell %d is styled: %+v", c.phase, i, cl)
			}
		}
		for i, cl := range cells[n : len(cells)-1] {
			if cl.r != ' ' || !plain(cl) {
				t.Errorf("phase %d: cell %d past the name = %+v, want a plain blank", c.phase, i, cl)
			}
		}
		star := cells[len(cells)-1]
		if star.r != c.glyph || !star.bold || star.underline || star.fg != "#FFFFFF" || star.bg != "" {
			t.Errorf("phase %d: star = %+v, want bold white %q with no background", c.phase, star, c.glyph)
		}
	}
}

func TestShurikenLodgesAndFlashesBloodRedOnImpact(t *testing.T) {
	withColor(t)
	cells := shurikenRow(t, shortName, shortMarks, 20, 4)
	n := len([]rune(shortName))
	if len(cells) != n+2 {
		t.Fatalf("%d cells, want the name, a blank and the lodged star (%d)", len(cells), n+2)
	}
	for i, cl := range cells[:n] {
		if !shortMarks[i] {
			if !plain(cl) {
				t.Errorf("unmatched cell %d is styled: %+v", i, cl)
			}
			continue
		}
		// Pale text on crimson at the peak, and the underline only under the last matched rune.
		if !cl.bold || !near(t, cl.fg, "#FFD9DE") || !near(t, cl.bg, "#B3001B") {
			t.Errorf("matched cell %d = %+v, want bold #FFD9DE on #B3001B", i, cl)
		}
		if cl.underline != (i == n-1) {
			t.Errorf("matched cell %d underline = %v, want only the last rune underlined", i, cl.underline)
		}
	}
	if gap := cells[n]; gap.r != ' ' || !plain(gap) {
		t.Errorf("cell between the name and the star = %+v, want a plain blank", gap)
	}
	if star := cells[n+1]; star.r != '✶' || !star.bold || star.bg != "" || !near(t, star.fg, "#E0334C") {
		t.Errorf("lodged star = %+v, want a bold ✶ in #E0334C with no background", star)
	}
}

func TestShurikenFlashCoolsThroughMaroonBackToBlue(t *testing.T) {
	withColor(t)
	for _, c := range []struct {
		phase          int
		fg, bg, starFg string // bg "" means no background
	}{
		{10, "#C4C9E6", "#7D0217", "#B05A84"},
		{19, "#6CB1F1", "#2D0610", "#6795D9"}, // the last step with a background (i is just over 0.15)
		{20, "#63AEF2", "", "#5F9CE2"},
		{22, "#4FA9F5", "", "#4FA9F5"}, // cooled: blue again
		{35, "#4FA9F5", "", "#4FA9F5"},
	} {
		cells := shurikenRow(t, shortName, shortMarks, 20, c.phase)
		m, star := cells[1], cells[len(cells)-1]
		if !near(t, m.fg, c.fg) || (c.bg == "") != (m.bg == "") || (c.bg != "" && !near(t, m.bg, c.bg)) {
			t.Errorf("phase %d: matched cell = fg %s bg %q, want fg %s bg %q", c.phase, m.fg, m.bg, c.fg, c.bg)
		}
		if star.r != '✶' || !near(t, star.fg, c.starFg) {
			t.Errorf("phase %d: star = %q %s, want ✶ %s", c.phase, star.r, star.fg, c.starFg)
		}
	}
}

func TestShurikenUnderlineSweepsLeftAcrossTheMatchedRunesOnly(t *testing.T) {
	withColor(t)
	// "web-prod-01" is 11 runes; the front starts at 10 and moves 3 cells a step.
	for _, c := range []struct {
		phase int
		want  []int // matched runes underlined
	}{
		{3, nil},
		{4, nil}, // the last rune is unmatched, so the first position underlines nothing
		{5, []int{7}},
		{6, []int{4, 5, 6, 7}},
		{7, []int{1, 2, 4, 5, 6, 7}},
		{8, []int{0, 1, 2, 4, 5, 6, 7}},
		{35, []int{0, 1, 2, 4, 5, 6, 7}}, // stays until the next throw
	} {
		under := map[int]bool{}
		for _, i := range c.want {
			under[i] = true
		}
		for i, cl := range shurikenRow(t, longName, longMarks, 30, c.phase)[:len(longMarks)] {
			if cl.underline != under[i] {
				t.Errorf("phase %d: rune %d (%q) underline = %v, want %v", c.phase, i, cl.r, cl.underline, under[i])
			}
		}
	}
}

func TestShurikenStartsAgainAfterThirtySixSteps(t *testing.T) {
	withColor(t)
	for _, phase := range []int{0, 2, 4, 7} {
		want := highlightRow(longName, longMarks, 30, settings.HighlightShuriken, phase)
		for _, again := range []int{phase + 36, phase + 72} {
			if got := highlightRow(longName, longMarks, 30, settings.HighlightShuriken, again); got != want {
				t.Errorf("phase %d drew %q, phase %d drew %q", again, got, phase, want)
			}
		}
	}
}

func TestShurikenNeverStylesAnUnmatchedRune(t *testing.T) {
	withColor(t)
	for phase := 0; phase < 36; phase++ {
		for i, cl := range shurikenRow(t, longName, longMarks, 30, phase)[:len(longMarks)] {
			if !longMarks[i] && !plain(cl) {
				t.Errorf("phase %d: unmatched rune %d (%q) is styled: %+v", phase, i, cl.r, cl)
			}
		}
	}
}

func TestShurikenDrawsOnlyInTheCellsTheNameLeavesFree(t *testing.T) {
	withColor(t)
	n := len([]rune(shortName))
	for phase := 0; phase < 36; phase++ {
		draw := func(width int) string {
			return ansi.Strip(highlightRow(shortName, shortMarks, width, settings.HighlightShuriken, phase))
		}
		if got := draw(n); got != shortName {
			t.Errorf("phase %d, no free cell: drew %q, want the name alone", phase, got)
		}
		// Two free cells: the lodged cell (one past a blank) fits, a flight cell further right does not.
		got, want := draw(n+2), shortName
		if phase%36 >= 3 { // before that the star is 4, 2 or 1 cells beyond its lodged cell
			want = shortName + " " + string([]rune(got)[n+1])
		}
		if got != want {
			t.Errorf("phase %d, two free cells: drew %q, want %q", phase, got, want)
		}
	}
}

func TestShurikenNeverOverflowsItsWidthOrMovesTheName(t *testing.T) {
	withColor(t)
	for width := 0; width <= 20; width++ {
		for phase := 0; phase < 36; phase++ {
			got := highlightRow(longName, longMarks, width, settings.HighlightShuriken, phase)
			if w := ansi.StringWidth(got); w > width {
				t.Fatalf("width %d, phase %d: drew %d cells: %q", width, phase, w, ansi.Strip(got))
			}
			if plain := ansi.Strip(got); !strings.HasPrefix(plain, longName[:min(width, len(longName))]) && width >= len(longName) {
				t.Fatalf("width %d, phase %d: name moved or covered: %q", width, phase, plain)
			}
		}
	}
}

func TestShurikenCutNameKeepsItsClipMarkerAndHasNoStar(t *testing.T) {
	withColor(t)
	for phase := 0; phase < 36; phase++ {
		got := highlightRow(longName, longMarks, 6, settings.HighlightShuriken, phase)
		if plain := ansi.Strip(got); plain != "web-p~" {
			t.Errorf("phase %d: drew %q, want %q", phase, plain, "web-p~")
		}
	}
}

func TestShurikenStarIsOnTheHostListAndNotInTheHostDetail(t *testing.T) {
	withColor(t)
	m := New(fixedHosts(named("web-01"), named("web-02.example.com")), "name:web")
	m.Options.Highlight = settings.HighlightShuriken
	m.Phase = 4
	// One star per Host list row that has room for it. The side-by-side list is
	// only as wide as the longest name, so that row has none; the Host detail
	// draws a tile, which never has a star.
	want := map[settings.Layout]int{settings.LayoutStacked: 2, settings.LayoutSideBySide: 1}
	inBothLayouts(t, func(t *testing.T, l settings.Layout) {
		m.Options.Layout = l
		if n := strings.Count(ansi.Strip(m.View(120, 40)), "✶"); n != want[l] {
			t.Errorf("the lodged star is drawn %d times, want %d", n, want[l])
		}
	})
}
