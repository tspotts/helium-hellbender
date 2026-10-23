package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// layoutLines is the stripped View of a picker in layout l over hs.
func layoutLines(l settings.Layout, width, height int, hs ...model.Host) []string {
	m := New(fixedHosts(hs...), "x")
	m.Options.Layout = l
	return strings.Split(strip(m.View(width, height)), "\n")
}

// inBothLayouts runs f as a subtest per Layout, stacked then side by side, for
// a test whose claim holds in both.
func inBothLayouts(t *testing.T, f func(t *testing.T, l settings.Layout)) {
	t.Helper()
	for _, c := range []struct {
		name   string
		layout settings.Layout
	}{{"stacked", settings.LayoutStacked}, {"side-by-side", settings.LayoutSideBySide}} {
		t.Run(c.name, func(t *testing.T) { f(t, c.layout) })
	}
}

// sideLines is the stripped View of a side-by-side picker over hs.
func sideLines(width, height int, hs ...model.Host) []string {
	return layoutLines(settings.LayoutSideBySide, width, height, hs...)
}

func named(name string) model.Host {
	h := tiledHost()
	h.Name = name
	return h
}

func TestSideBySideShowsTheHostDetailBesideTheHostList(t *testing.T) {
	lines := sideLines(120, 30, named("a1.example.com"), named("a2.example.com"))
	sel := lineIndex(lines, "▌ a1.example.com")
	if sel < 0 {
		t.Fatalf("no Selection row:\n%s", strings.Join(lines, "\n"))
	}
	if i := lineIndex(lines, "│  CHEF"); i <= sel || !strings.Contains(lines[i], "│ │  CHEF") {
		t.Fatalf("want the tiles in the right pane:\n%s", strings.Join(lines, "\n"))
	}
}

func TestAutoFallsBackToStackedBelow100Columns(t *testing.T) {
	hs := []model.Host{named("a1.example.com"), named("a2.example.com")}
	out := layoutLines(settings.LayoutAuto, 99, 40, hs...)
	i := lineIndex(out, "│  CHEF")
	if i < 0 || !strings.HasPrefix(out[i], "│  CHEF") {
		t.Fatalf("at 99 columns the tiles should start at column 0:\n%s", strings.Join(out, "\n"))
	}
	out = layoutLines(settings.LayoutAuto, 100, 40, hs...)
	if i := lineIndex(out, "│  CHEF"); i < 0 || strings.HasPrefix(out[i], "│  CHEF") {
		t.Fatalf("at 100 columns the tiles should be in the right pane:\n%s", strings.Join(out, "\n"))
	}
}

func TestSideBySideStaysSideBySideInANarrowTerminal(t *testing.T) {
	for _, width := range []int{60, 99} {
		out := sideLines(width, 40, named("a1.example.com"), named("a2.example.com"))
		if i := lineIndex(out, "▌ a1.example.com"); i < 0 || !strings.Contains(out[i], "│ ╭") {
			t.Errorf("width %d: want the Host detail beside the list:\n%s", width, strings.Join(out, "\n"))
		}
	}
}

func TestStackedStaysStackedInAWideTerminal(t *testing.T) {
	out := layoutLines(settings.LayoutStacked, 160, 40, named("a1.example.com"), named("a2.example.com"))
	if i := lineIndex(out, "│  CHEF"); i < 0 || !strings.HasPrefix(out[i], "│  CHEF") {
		t.Fatalf("the tiles should start at column 0:\n%s", strings.Join(out, "\n"))
	}
}

// paneColumn is the cell where the right pane's first tile starts.
func paneColumn(t *testing.T, lines []string) int {
	t.Helper()
	i := lineIndex(lines, "╭")
	if i < 0 {
		t.Fatalf("no tile in:\n%s", strings.Join(lines, "\n"))
	}
	return lipgloss.Width(lines[i][:strings.Index(lines[i], "╭")])
}

func TestSideBySideListPaneFitsTheLongestHostName(t *testing.T) {
	// "a1.example.com" is 14 cells: marker 2, so the list pane is the 20-cell
	// minimum, then a 3-cell divider.
	if got := paneColumn(t, sideLines(120, 30, named("a1.example.com"))); got != 23 {
		t.Errorf("short names: right pane at %d, want 23", got)
	}
	// 30 cells + marker 2 = 32, then the divider.
	if got := paneColumn(t, sideLines(120, 30, named(strings.Repeat("h", 30)))); got != 35 {
		t.Errorf("30-cell name: right pane at %d, want 35", got)
	}
}

func TestSideBySideListPaneIsClampedTo40Percent(t *testing.T) {
	if got := paneColumn(t, sideLines(120, 30, named(strings.Repeat("h", 90)))); got != 48+3 {
		t.Errorf("right pane at %d, want 51", got)
	}
}

func TestSideBySideHostListGetsTheFullHeight(t *testing.T) {
	var hs []model.Host
	for i := 1; i <= 8; i++ {
		hs = append(hs, named(fmt.Sprintf("a%d.example.com", i)))
	}
	lines := sideLines(120, 14, hs...)
	rows := 0
	for _, l := range lines {
		if strings.HasPrefix(l, "▌ a") || strings.HasPrefix(l, "  a") {
			rows++
		}
	}
	if rows != 8 {
		t.Errorf("list rows = %d, want all 8:\n%s", rows, strings.Join(lines, "\n"))
	}
}

func TestSideBySideStaysWithinTheTerminal(t *testing.T) {
	for _, size := range [][2]int{{20, 20}, {60, 24}, {100, 8}, {120, 24}, {200, 50}} {
		out := strip(func() string {
			m := New(fixedHosts(named("a1.example.com"), named("a2.example.com")), "x")
			m.Options.Layout = settings.LayoutSideBySide
			return m.View(size[0], size[1])
		}())
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(lines) > size[1] {
			t.Errorf("%v: %d lines", size, len(lines))
		}
		for _, l := range lines {
			if lipgloss.Width(l) > size[0] {
				t.Errorf("%v: line wider than the terminal: %q", size, l)
			}
		}
	}
}
