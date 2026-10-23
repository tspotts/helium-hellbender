package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

func withColor(t *testing.T) {
	t.Helper()
	old := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(old) })
}

func TestEveryHighlightStyleKeepsTheMatchedTextAndItsWidth(t *testing.T) {
	withColor(t)
	marks := []bool{false, true, true, false, true, true}
	for hs := settings.HighlightUnderline; hs <= settings.HighlightShuriken; hs++ {
		got := highlight("web-01", marks, 6, hs, 3)
		if ansi.Strip(got) != "web-01" {
			t.Errorf("style %d: text = %q", hs, ansi.Strip(got))
		}
		if hs != settings.HighlightUnderline && !strings.Contains(got, "\x1b[") {
			t.Errorf("style %d: no styling in %q", hs, got)
		}
	}
}

func TestGradientColoursEveryMatchedCharacterDifferently(t *testing.T) {
	withColor(t)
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
	for hs := settings.HighlightUnderline; hs <= settings.HighlightBlackhole; hs++ {
		if Animated(hs) != (hs >= settings.HighlightShimmer) {
			t.Errorf("style %d: Animated = %v", hs, Animated(hs))
		}
	}
}

func TestEveryAnimatedStyleChangesWithPhase(t *testing.T) {
	withColor(t)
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
	withColor(t)
	marks := []bool{true, true, true, true}
	for hs := settings.HighlightShimmer; hs <= settings.HighlightCursor; hs++ {
		if highlight("abcd", marks, 4, hs, 9) != highlight("abcd", marks, 4, hs, 9) {
			t.Errorf("style %d: same phase drew different frames", hs)
		}
	}
}

func TestPulseColoursTheWholeRunAlike(t *testing.T) {
	withColor(t)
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
	withColor(t)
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
	withColor(t)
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
	withColor(t)
	got := highlight("abcdef", []bool{true, true, true, true, true, true}, 4, settings.HighlightCursor, 0)
	if ansi.Strip(got) != "abc~" {
		t.Errorf("got %q", ansi.Strip(got))
	}
}

func TestEveryHighlightNameHasARendererInThePicker(t *testing.T) {
	withColor(t)
	marks := []bool{false, true, true, false, true, true}
	plain := highlight("web-01", marks, 6, settings.HighlightUnderline, 3)
	for _, name := range settings.HighlightNames() {
		hs, err := settings.ParseHighlight(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := highlight("web-01", marks, 6, hs, 3)
		if ansi.Strip(got) != "web-01" {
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
