package picker

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestViewNoLineIsWiderThanTheWidth(t *testing.T) {
	h := tiledHost()
	h.Aliases = []string{"alias-one.example.com", "alias-two.example.com"}
	for i := range h.Sources {
		h.Sources[i].Labels = []string{"team:search", "tier:frontend-long-label"}
	}
	for width := 20; width <= 80; width++ {
		m := New(fixedHosts(h, h), "x")
		m.Footer = "stale: gcp"
		for _, line := range strings.Split(m.View(width, 60), "\n") {
			if w := lipgloss.Width(strip(line)); w > width {
				t.Fatalf("w=%d: line is %d cells: %q", width, w, strip(line))
			}
		}
	}
}

func TestViewKeepsLegendAndKeyHintsWhenTheyFit(t *testing.T) {
	m := New(fixedHosts(tiledHost()), "x")
	out := strip(m.View(100, 40))
	for _, want := range []string{"★ value this Host uses  · value another Source overrode", "enter: connect  esc: cancel"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}
