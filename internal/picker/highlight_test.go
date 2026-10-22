package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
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
	for hs := HighlightUnderline; hs <= HighlightShimmer; hs++ {
		got := highlight("web-01", marks, 6, hs, 3)
		if ansi.Strip(got) != "web-01" {
			t.Errorf("style %d: text = %q", hs, ansi.Strip(got))
		}
		if hs != HighlightUnderline && !strings.Contains(got, "\x1b[") {
			t.Errorf("style %d: no styling in %q", hs, got)
		}
	}
}

func TestGradientColoursEveryMatchedCharacterDifferently(t *testing.T) {
	withColor(t)
	got := highlight("abcd", []bool{true, true, true, true}, 4, HighlightSunset, 0)
	if n := strings.Count(got, "\x1b[1;38;2;"); n != 4 {
		t.Errorf("styled cells = %d in %q", n, got)
	}
	if got == highlight("abcd", []bool{true, true, true, true}, 4, HighlightSunset, 5) {
		t.Error("phase did not move the gradient")
	}
}

func TestGradientWrapsWithoutASeam(t *testing.T) {
	for _, s := range []HighlightStyle{HighlightSunset, HighlightAurora, HighlightOcean, HighlightEmber} {
		if a, b := gradientColor(gradients[s], 0), gradientColor(gradients[s], gradientPeriod); a != b {
			t.Errorf("style %d: %s != %s", s, a, b)
		}
	}
}

func TestOnlyShimmerIsAnimated(t *testing.T) {
	for hs := HighlightUnderline; hs <= HighlightShimmer; hs++ {
		if hs.Animated() != (hs == HighlightShimmer) {
			t.Errorf("style %d: Animated = %v", hs, hs.Animated())
		}
	}
}
