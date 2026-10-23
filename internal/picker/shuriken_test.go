package picker

import (
	"strconv"
	"strings"
	"testing"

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
		cells := shurikenRow(t,shortName, shortMarks, 20, c.phase)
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
