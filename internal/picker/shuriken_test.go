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
