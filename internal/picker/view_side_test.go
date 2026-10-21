package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// sideLines is the stripped View of a side-by-side picker over hs.
func sideLines(width, height int, hs ...model.Host) []string {
	m := New(fixedHosts(hs...), "x")
	m.Layout = LayoutSideBySide
	return strings.Split(strip(m.View(width, height)), "\n")
}

func named(name string) model.Host {
	h := tiledHost()
	h.Name = name
	return h
}

func TestSideBySideShowsTheHostDetailBesideTheHostList(t *testing.T) {
	lines := sideLines(120, 30, named("a1.example.com"), named("a2.example.com"))
	i := lineIndex(lines, "│  CHEF")
	if i < 0 || !strings.HasPrefix(lines[i], "▌ a1.example.com") {
		t.Fatalf("want the first tile row beside the Selection:\n%s", strings.Join(lines, "\n"))
	}
	if j := lineIndex(lines, "  a2.example.com"); j <= i-1 && j >= 0 && !strings.Contains(lines[j], "│") {
		t.Errorf("the list should sit left of a divider:\n%s", strings.Join(lines, "\n"))
	}
}

func TestSideBySideFallsBackToStackedBelow100Columns(t *testing.T) {
	out := sideLines(99, 40, named("a1.example.com"), named("a2.example.com"))
	i := lineIndex(out, "│  CHEF")
	if i < 0 || !strings.HasPrefix(out[i], "│  CHEF") {
		t.Fatalf("at 99 columns the tiles should start at column 0:\n%s", strings.Join(out, "\n"))
	}
	out = sideLines(100, 40, named("a1.example.com"), named("a2.example.com"))
	if i := lineIndex(out, "│  CHEF"); i < 0 || strings.HasPrefix(out[i], "│  CHEF") {
		t.Fatalf("at 100 columns the tiles should be in the right pane:\n%s", strings.Join(out, "\n"))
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
	for _, size := range [][2]int{{100, 8}, {120, 24}, {200, 50}} {
		out := strip(func() string {
			m := New(fixedHosts(named("a1.example.com"), named("a2.example.com")), "x")
			m.Layout = LayoutSideBySide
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
