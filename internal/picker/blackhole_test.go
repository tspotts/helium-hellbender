package picker

import (
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// blackholeLoop is the phases from one fall to the next: the story is 96
// steps and advances four a phase.
const blackholeLoop = 24

func blackhole(t *testing.T, name string, marks []bool, phase int) []cell {
	t.Helper()
	return decode(t, highlight(name, marks, 40, settings.HighlightBlackhole, phase))
}

func allMarked(s string) []bool {
	m := make([]bool, len([]rune(s)))
	for i := range m {
		m[i] = true
	}
	return m
}

func runes(cs []cell) string {
	var b strings.Builder
	for _, c := range cs {
		b.WriteRune(c.r)
	}
	return b.String()
}

// channel is channel k (0 red, 1 green, 2 blue) of a "#RRGGBB" colour.
func channel(t *testing.T, hex string, k int) int {
	t.Helper()
	if len(hex) != 7 {
		t.Fatalf("not a colour: %q", hex)
	}
	n, err := strconv.ParseInt(hex[1+2*k:3+2*k], 16, 0)
	if err != nil {
		t.Fatalf("not a colour: %q", hex)
	}
	return int(n)
}

func TestBlackholeAtRestIsBoldBlueAndUnmatchedTextIsUntouched(t *testing.T) {
	withColor(t)
	marks := []bool{false, false, false, false, true, true, true, true, false, false, false}
	got := blackhole(t, "web-prod-01", marks, 0)
	if runes(got) != "web-prod-01" {
		t.Fatalf("text = %q", runes(got))
	}
	for i, c := range got {
		if marks[i] && (!c.bold || c.fg != "#7FB8FF" || c.bg != "") {
			t.Errorf("matched cell %d (%q) = %+v, want bold #7FB8FF", i, c.r, c)
		}
		if !marks[i] && !plain(c) {
			t.Errorf("unmatched cell %d (%q) is styled: %+v", i, c.r, c)
		}
	}
}

func TestBlackholeStretchesTheMatchTowardItsMiddleAndLeavesOneStar(t *testing.T) {
	withColor(t)
	// Phase 12 is story step 48, and so on at four steps a phase.
	for phase, want := range map[int]string{
		9: "prod", 12: "╾ro╼", 14: "╌╾╼╌", 16: " ╴╶ ", 18: "    ", 20: "  ✦ ", 23: "    ",
	} {
		if got := runes(blackhole(t, "prod", allMarked("prod"), phase)); got != want {
			t.Errorf("phase %d = %q, want %q", phase, got, want)
		}
	}
}

func TestBlackholeStarFadesAndStretchedCellsDim(t *testing.T) {
	withColor(t)
	star := func(phase int) cell { return blackhole(t, "prod", allMarked("prod"), phase)[2] }
	if a, b := channel(t, star(19).fg, 0), channel(t, star(22).fg, 0); a <= b {
		t.Errorf("the star did not fade: red channel %d at phase 19, %d at phase 22", a, b)
	}
	if c := blackhole(t, "prod", allMarked("prod"), 16)[1]; c.r != '╴' || channel(t, c.fg, 1) >= channel(t, "#7FB8FF", 1) {
		t.Errorf("a stretched cell is %+v, want a ╴ with less green than the resting blue", c)
	}
}

func TestBlackholeStartsAgainAfterTwentyFourPhases(t *testing.T) {
	withColor(t)
	for phase := 0; phase < blackholeLoop; phase++ {
		a := highlight("web-prod-01", longMarks, 11, settings.HighlightBlackhole, phase)
		b := highlight("web-prod-01", longMarks, 11, settings.HighlightBlackhole, phase+blackholeLoop)
		if a != b {
			t.Fatalf("phase %d drew %q, phase %d drew %q", phase, a, phase+blackholeLoop, b)
		}
	}
}

func TestBlackholeNeverChangesTheWidthOfARun(t *testing.T) {
	withColor(t)
	for _, name := range []string{"p", "pr", "prod", "cluster-eu", "日本語", "ab日本"} {
		for phase := 0; phase < blackholeLoop; phase++ {
			got := highlight(name, allMarked(name), 40, settings.HighlightBlackhole, phase)
			if w, want := ansi.StringWidth(got), ansi.StringWidth(name); w != want {
				t.Errorf("%q phase %d is %d cells wide, want %d: %q", name, phase, w, want, ansi.Strip(got))
			}
		}
	}
}

func TestBlackholeFallsIntoEachMatchedRunOnItsOwn(t *testing.T) {
	withColor(t)
	marks := []bool{true, true, false, true, true}
	if got := ansi.Strip(highlight("abcde", marks, 5, settings.HighlightBlackhole, 20)); got != " ✦c ✦" {
		t.Errorf("two runs of two at phase 20 = %q, want a star in each and the unmatched c left alone", got)
	}
}
