package picker

import (
	"math/bits"
	"slices"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// meltLoop is the phases from one melt to the next: a 64-phase cycle.
const meltLoop = 64

// meltStyles are the two Highlight styles that melt a match, with the colour a
// matched cell rests in and how tall a glyph of that style is: a letter is the
// tallest, then each glyph on the way down, and a blank cell is nothing.
var meltStyles = []struct {
	name   string
	style  settings.Highlight
	solid  string
	height func(r rune) int
}{
	{"melt", settings.HighlightMelt, "#EBD9FF", func(r rune) int {
		if i := slices.Index([]rune("▁▂▃▄▅▆▇"), r); i >= 0 {
			return i + 1
		}
		return letterOrBlankHeight(r)
	}},
	{"drip", settings.HighlightDrip, "#CFEFFF", func(r rune) int {
		if r >= 0x2800 && r <= 0x28FF {
			return bits.OnesCount8(uint8(r - 0x2800))
		}
		return letterOrBlankHeight(r)
	}},
}

func letterOrBlankHeight(r rune) int {
	if r == ' ' {
		return 0
	}
	return 99
}

func meltCells(t *testing.T, style settings.Highlight, name string, phase int) []cell {
	t.Helper()
	return decode(t, highlight(name, allMarked(name), 40, style, phase))
}

func TestMeltStylesRestAsTheMatchInTheirColourAndLeaveOtherTextUntouched(t *testing.T) {
	marks := []bool{false, false, false, false, true, true, true, true, false, false, false}
	for _, ms := range meltStyles {
		got := decode(t, highlight("web-prod-01", marks, 40, ms.style, 0))
		if runes(got) != "web-prod-01" {
			t.Fatalf("%s: text = %q", ms.name, runes(got))
		}
		for i, c := range got {
			if marks[i] && (!c.bold || c.fg != ms.solid || c.bg != "") {
				t.Errorf("%s: matched cell %d (%q) = %+v, want bold %s", ms.name, i, c.r, c, ms.solid)
			}
			if !marks[i] && !plain(c) {
				t.Errorf("%s: unmatched cell %d (%q) is styled: %+v", ms.name, i, c.r, c)
			}
		}
	}
}

func TestMeltStylesHoldTheMatchSolidBeforeAnyLetterLetsGo(t *testing.T) {
	for _, ms := range meltStyles {
		for phase := 0; phase < 10; phase++ {
			if got := runes(meltCells(t, ms.style, "prod", phase)); got != "prod" {
				t.Errorf("%s phase %d = %q, want prod", ms.name, phase, got)
			}
		}
	}
}

func TestMeltStylesLettersLetGoAtTheirOwnTime(t *testing.T) {
	for _, ms := range meltStyles {
		name := "cluster-eu-prod"
		seen := false
		for phase := 0; phase < meltLoop && !seen; phase++ {
			var whole, gone bool
			for _, c := range meltCells(t, ms.style, name, phase) {
				whole = whole || ms.height(c.r) == 99
				gone = gone || ms.height(c.r) < 99
			}
			seen = whole && gone
		}
		if !seen {
			t.Errorf("%s: no phase has a letter still whole while another is melting", ms.name)
		}
	}
}

func TestMeltStylesShrinkEveryLetterFromTheTopUntilItIsBlank(t *testing.T) {
	for _, ms := range meltStyles {
		name := "prod"
		prev := []int{99, 99, 99, 99}
		for phase := 0; phase <= 46; phase++ {
			for i, c := range meltCells(t, ms.style, name, phase) {
				h := ms.height(c.r)
				if h > prev[i] {
					t.Errorf("%s phase %d: cell %d grew from height %d to %d (%q)", ms.name, phase, i, prev[i], h, c.r)
				}
				prev[i] = h
			}
		}
		if got := runes(meltCells(t, ms.style, name, 46)); got != "    " {
			t.Errorf("%s phase 46 = %q, want every letter gone", ms.name, got)
		}
	}
}

func TestMeltStylesLettersStayGoneUntilTheyReform(t *testing.T) {
	for _, ms := range meltStyles {
		for phase := 46; phase < 52; phase++ {
			if got := runes(meltCells(t, ms.style, "prod", phase)); got != "    " {
				t.Errorf("%s phase %d = %q, want every letter gone", ms.name, phase, got)
			}
		}
	}
}

func TestMeltStylesLettersRiseAgainWhenTheyReform(t *testing.T) {
	for _, ms := range meltStyles {
		prev := []int{0, 0, 0, 0}
		for phase := 52; phase < meltLoop; phase++ {
			for i, c := range meltCells(t, ms.style, "prod", phase) {
				h := ms.height(c.r)
				if h < prev[i] {
					t.Errorf("%s phase %d: cell %d shrank from height %d to %d (%q)", ms.name, phase, i, prev[i], h, c.r)
				}
				prev[i] = h
			}
		}
		if prev[0] == 0 {
			t.Errorf("%s: the first letter has not started to reform by the end of the cycle", ms.name)
		}
	}
}

func TestMeltStylesStartAgainAfterSixtyFourPhases(t *testing.T) {
	for _, ms := range meltStyles {
		for phase := 0; phase < meltLoop; phase++ {
			a := highlight("web-prod-01", longMarks, 11, ms.style, phase)
			b := highlight("web-prod-01", longMarks, 11, ms.style, phase+meltLoop)
			if a != b {
				t.Fatalf("%s phase %d drew %q, phase %d drew %q", ms.name, phase, a, phase+meltLoop, b)
			}
		}
	}
}

func TestMeltStylesDarkenAsTheLetterMelts(t *testing.T) {
	for _, ms := range meltStyles {
		// Phase 22 has "prod" part way down: the cells still drawn are dimmer
		// than the resting colour.
		for _, c := range meltCells(t, ms.style, "prod", 22) {
			if c.r == ' ' || c.fg == ms.solid {
				continue // blank, or not yet let go
			}
			if got := channel(t, c.fg, 1); got >= channel(t, ms.solid, 1) {
				t.Errorf("%s: a melting cell %q has green %d, want less than the resting %d", ms.name, c.r, got, channel(t, ms.solid, 1))
			}
		}
	}
}

func TestMeltStylesNeverChangeTheWidthOfARun(t *testing.T) {
	for _, ms := range meltStyles {
		for _, name := range []string{"p", "pr", "prod", "cluster-eu", "日本語", "ab日本"} {
			for phase := 0; phase < meltLoop; phase++ {
				got := highlight(name, allMarked(name), 40, ms.style, phase)
				if w, want := ansi.StringWidth(got), ansi.StringWidth(name); w != want {
					t.Errorf("%s %q phase %d is %d cells wide, want %d: %q", ms.name, name, phase, w, want, ansi.Strip(got))
				}
			}
		}
	}
}

func TestMeltStylesAreAnimated(t *testing.T) {
	for _, ms := range meltStyles {
		if !Animated(ms.style) {
			t.Errorf("%s is not Animated", ms.name)
		}
	}
}
