package picker

import (
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
)

func TestViewNoLineIsWiderThanTheWidth(t *testing.T) {
	h := named("web-01.a-long-subdomain.prod.example.com") // wider than the narrowest terminal, so the Host list rows are clipped
	for i := range h.Sources {
		h.Sources[i].Rows = modeltest.LabelRows("team:search", "tier:frontend-long-label")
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

func TestViewKeepsKeyHintsAndDrawsNoLegend(t *testing.T) {
	m := New(fixedHosts(tiledHost()), "x")
	out := strip(m.View(100, 40))
	if !strings.Contains(out, "enter: connect  esc: cancel") {
		t.Fatalf("missing key hints in:\n%s", out)
	}
	if strings.Contains(out, "value this Host uses") {
		t.Fatalf("legend drawn:\n%s", out)
	}
}

func TestNoTileIsWiderThanAboutHalfTheWidth(t *testing.T) {
	tops := regexp.MustCompile(`╭─*╮`)
	for width := 20; width <= 160; width++ {
		limit := max((width-tileGap)/2, tileCapFloor) // the floor keeps tiles readable in a narrow pane
		for _, line := range viewLines(manyFieldsHost(), width, 60) {
			for _, top := range tops.FindAllString(line, -1) {
				if w := lipgloss.Width(top); w > limit {
					t.Fatalf("w=%d: tile is %d cells, cap %d: %q", width, w, limit, line)
				}
			}
		}
	}
}
