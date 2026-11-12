package picker

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

func TestEveryHighlightStyleKeepsTheMatchedTextAndItsWidth(t *testing.T) {
	marks := []bool{false, true, true, false, true, true}
	for hs := settings.HighlightUnderline; hs <= settings.HighlightSpinline; hs++ {
		got := highlight("web-01", marks, 6, hs, 3)
		if hs == settings.HighlightSpinline {
			// The head replaces the matched character it is on.
			if w := ansi.StringWidth(got); w != 6 {
				t.Errorf("style %d: width = %d in %q", hs, w, ansi.Strip(got))
			}
		} else if ansi.Strip(got) != "web-01" {
			t.Errorf("style %d: text = %q", hs, ansi.Strip(got))
		}
		if hs != settings.HighlightUnderline && !strings.Contains(got, "\x1b[") {
			t.Errorf("style %d: no styling in %q", hs, got)
		}
	}
}

func TestGradientColoursEveryMatchedCharacterDifferently(t *testing.T) {
	got := highlight("abcd", []bool{true, true, true, true}, 4, settings.HighlightSunset, 0)
	if n := strings.Count(got, "\x1b[1;38;2;"); n != 4 {
		t.Errorf("styled cells = %d in %q", n, got)
	}
	if got == highlight("abcd", []bool{true, true, true, true}, 4, settings.HighlightSunset, 5) {
		t.Error("phase did not move the gradient")
	}
}

func TestGradientWrapsWithoutASeam(t *testing.T) {
	for _, s := range []settings.Highlight{settings.HighlightSunset, settings.HighlightAurora, settings.HighlightOcean, settings.HighlightEmber, settings.HighlightRainbow} {
		if a, b := gradientColor(gradients[s], 0), gradientColor(gradients[s], gradientPeriod); a != b {
			t.Errorf("style %d: %s != %s", s, a, b)
		}
	}
}

func TestOnlyTheMotionStylesAreAnimated(t *testing.T) {
	for hs := settings.HighlightUnderline; hs <= settings.HighlightDrip; hs++ {
		if Animated(hs) != (hs >= settings.HighlightShimmer) {
			t.Errorf("style %d: Animated = %v", hs, Animated(hs))
		}
	}
}

func TestEveryAnimatedStyleChangesWithPhase(t *testing.T) {
	marks := []bool{true, true, true, true, true, true, true, true}
	for hs := settings.HighlightShimmer; hs <= settings.HighlightCursor; hs++ {
		seen := map[string]bool{}
		for phase := 0; phase < 48; phase++ {
			seen[highlight("abcdefgh", marks, 8, hs, phase)] = true
		}
		if len(seen) < 2 {
			t.Errorf("style %d: 48 phases drew %d distinct frames", hs, len(seen))
		}
	}
}

func TestEveryAnimatedStyleIsAFunctionOfPhaseAlone(t *testing.T) {
	marks := []bool{true, true, true, true}
	for hs := settings.HighlightShimmer; hs <= settings.HighlightCursor; hs++ {
		first, second := highlight("abcd", marks, 4, hs, 9), highlight("abcd", marks, 4, hs, 9)
		if first != second {
			t.Errorf("style %d: same phase drew different frames", hs)
		}
	}
}

func TestPulseColoursTheWholeRunAlike(t *testing.T) {
	got := highlight("abcd", []bool{true, true, true, true}, 4, settings.HighlightPulse, 6)
	if n := strings.Count(got, "\x1b[1;38;2;"); n != 1 {
		t.Errorf("styled runs = %d in %q", n, got)
	}
}

func TestPingPongBouncesWithinItsRange(t *testing.T) {
	for step, want := range map[int]int{0: 0, 5: 5, 8: 8, 9: 7, 15: 1, 16: 0, 17: 1} {
		if got := pingPong(step, 8); got != want {
			t.Errorf("pingPong(%d, 8) = %d, want %d", step, got, want)
		}
	}
}

func TestCursorBouncesAlongTheMatchedCharactersOnly(t *testing.T) {
	// Matches at 1, 2 and 4 of "abcde": the cursor never lands on a, d or e.
	marks := []bool{false, true, true, false, true}
	at := func(phase int) int {
		got := highlight("abcde", marks, 5, settings.HighlightCursor, phase)
		if ansi.Strip(got) != "abcde" {
			t.Fatalf("phase %d: text = %q", phase, ansi.Strip(got))
		}
		for i, r := range "abcde" {
			if strings.Contains(got, "48;2;30;158;67m"+string(r)) {
				return i
			}
		}
		t.Fatalf("phase %d: no cursor in %q", phase, got)
		return -1
	}
	var path []int
	for phase := 0; phase < 12; phase += 2 {
		path = append(path, at(phase))
	}
	want := []int{1, 2, 4, 2, 1, 2}
	for i := range want {
		if path[i] != want[i] {
			t.Fatalf("cursor path = %v, want %v", path, want)
		}
	}
}

func TestCursorIsAbsentWithoutAMatchAndStaysOnASingleMatch(t *testing.T) {
	if got := highlight("abc", []bool{false, false, false}, 3, settings.HighlightCursor, 4); strings.Contains(got, "\x1b[") {
		t.Errorf("no match drew styling: %q", got)
	}
	for phase := 0; phase < 6; phase++ {
		got := highlight("abc", []bool{false, true, false}, 3, settings.HighlightCursor, phase)
		if !strings.Contains(got, "48;2;30;158;67mb") {
			t.Errorf("phase %d: cursor left the only match: %q", phase, got)
		}
	}
}

func TestCursorKeepsItsClipMarker(t *testing.T) {
	got := highlight("abcdef", []bool{true, true, true, true, true, true}, 4, settings.HighlightCursor, 0)
	if ansi.Strip(got) != "abc~" {
		t.Errorf("got %q", ansi.Strip(got))
	}
}

func TestSpinlineTurnsOneFramePerStepAndReversesWithTheHead(t *testing.T) {
	// All five matched, so the head bounces over a..e: positions 0 1 2 3 4 3 2 1 0.
	// The frames ─ \ │ / follow the position, so the glyph turns one frame per
	// step: forward heading right, backward heading left. A step lasts 1.4
	// phases, so some steps are one phase long and some two.
	marks := []bool{true, true, true, true, true}
	var got string
	for phase := 0; phase < 15; phase++ {
		out := highlight("abcde", marks, 5, settings.HighlightSpinline, phase)
		for _, r := range ansi.Strip(out) {
			if strings.ContainsRune("─\\│/", r) {
				got += string(r)
			}
		}
	}
	if want := `──\││/─//│\\─\│`; got != want {
		t.Errorf("glyphs over phases 0..14 = %q, want %q", got, want)
	}
}

func TestSpinlineHeadIsOnAMatchedCharacterAndIsBareGreen(t *testing.T) {
	// Matches at 1, 2 and 4 of "abcde": the head never lands on a, d or e.
	marks := []bool{false, true, true, false, true}
	for phase := 0; phase < 30; phase++ {
		got := highlight("abcde", marks, 5, settings.HighlightSpinline, phase)
		plain := []rune(ansi.Strip(got))
		if plain[0] != 'a' || plain[3] != 'd' {
			t.Fatalf("phase %d: head covered an unmatched character: %q", phase, plain)
		}
		if strings.Contains(got, "48;2;") {
			t.Fatalf("phase %d: a background block was drawn: %q", phase, got)
		}
		if !strings.Contains(got, "1;38;2;140;255;176m") {
			t.Fatalf("phase %d: no light green head in %q", phase, got)
		}
		if !strings.Contains(got, "1;38;2;74;222;128m") {
			t.Fatalf("phase %d: no bold green matched character in %q", phase, got)
		}
	}
}

func TestSpinlineIsAbsentWithoutAMatchAndStaysOnASingleMatch(t *testing.T) {
	if got := highlight("abc", []bool{false, false, false}, 3, settings.HighlightSpinline, 4); strings.Contains(got, "\x1b[") {
		t.Errorf("no match drew styling: %q", got)
	}
	for phase := 0; phase < 12; phase++ {
		got := []rune(ansi.Strip(highlight("abc", []bool{false, true, false}, 3, settings.HighlightSpinline, phase)))
		if got[0] != 'a' || got[2] != 'c' || got[1] == 'b' {
			t.Errorf("phase %d: head left the only match: %q", phase, got)
		}
	}
}

func TestSpinlineKeepsItsClipMarker(t *testing.T) {
	got := highlight("abcdef", []bool{true, true, true, true, true, true}, 4, settings.HighlightSpinline, 0)
	if w := ansi.StringWidth(got); w != 4 || !strings.HasSuffix(ansi.Strip(got), "~") {
		t.Errorf("got %q", ansi.Strip(got))
	}
}

func TestEveryHighlightNameHasARendererInThePicker(t *testing.T) {
	marks := []bool{false, true, true, false, true, true}
	plain := highlight("web-01", marks, 6, settings.HighlightUnderline, 3)
	for _, name := range settings.HighlightNames() {
		hs, err := settings.ParseHighlight(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := highlight("web-01", marks, 6, hs, 3)
		replaces := hs == settings.HighlightSpinline || hs == settings.HighlightPacman || slices.Contains(tteStyles, hs)
		if !replaces && ansi.Strip(got) != "web-01" {
			t.Errorf("%s: text = %q", name, ansi.Strip(got))
		}
		if hs != settings.HighlightUnderline && got == plain {
			t.Errorf("%s: drawn like the fallback underline, no renderer", name)
		}
	}
}

// Which styles advance Model.Phase, by name, so adding a style anywhere in the
// list cannot silently change it.
func TestAnimatedIsExactlyTheSweepingAndFlickeringStyles(t *testing.T) {
	static := map[string]bool{"underline": true, "amber": true, "pill": true, "orchid": true, "cyan": true,
		"sunset": true, "aurora": true, "ocean": true, "ember": true}
	for _, name := range settings.HighlightNames() {
		h, err := settings.ParseHighlight(name)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := Animated(h), !static[name]; got != want {
			t.Errorf("animated(%s) = %v, want %v", name, got, want)
		}
	}
}

// The picker_highlight list is two groups, static styles then animated ones,
// each sorted alphabetically: the order of the Theme modal, `hh __highlights`
// and the docs.
func TestHighlightNamesAreStaticThenAnimatedEachAlphabetical(t *testing.T) {
	var static, animated []string
	for _, name := range settings.HighlightNames() {
		h, err := settings.ParseHighlight(name)
		if err != nil {
			t.Fatal(err)
		}
		if Animated(h) {
			animated = append(animated, name)
		} else {
			static = append(static, name)
		}
	}
	sort.Strings(static)
	sort.Strings(animated)
	want := append(static, animated...)
	if got := settings.HighlightNames(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("HighlightNames = %v\nwant static first, then animated, each A-Z: %v", got, want)
	}
}
