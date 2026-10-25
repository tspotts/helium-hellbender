package picker

import (
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// uncached is m with no Host row cache, the reference a cached View must equal.
func uncached(m Model) Model {
	m.rowCache = nil
	return m
}

// A frame that differs from the last only in its Phase must not rebuild the
// matched runs and widths of the Host list rows it draws again.
func TestHostRowsAreMemoisedAcrossPhases(t *testing.T) {
	m := goldenModel(reporterFixture(), settings.HighlightPlasma, settings.LayoutSideBySide, 0)
	m.View(120, 30)
	rows := m.HostListRows(120, 30)
	if got := m.rowCache.computed; got != rows {
		t.Fatalf("first frame shaped %d rows, want the %d it draws", got, rows)
	}
	for phase := 1; phase <= 5; phase++ {
		m.Phase = phase
		m.View(120, 30)
	}
	if got := m.rowCache.computed; got != rows {
		t.Errorf("five more Phases shaped %d rows in all, want the first frame's %d", got, rows)
	}
}

// The cache never returns a row for a state it was not computed in: after the
// Query, a Host's data or the window width changes, View equals a View with no
// cache.
func TestHostRowsAreNotStale(t *testing.T) {
	hosts := []model.Host{
		{Name: "web-01.example.com"}, {Name: "web-02.example.com"}, {Name: "db-01.example.com"},
	}
	m := New(func(q string) []model.Host { return search.Run(hosts, search.Parse(q)) }, "web")
	m.Options.Highlight = settings.HighlightPlasma
	m.Options.Layout = settings.LayoutSideBySide

	check := func(step string, width int) {
		t.Helper()
		for _, phase := range []int{0, 1} {
			m.Phase = phase
			if got, want := m.View(width, 30), uncached(m).View(width, 30); got != want {
				t.Errorf("%s, Phase %d: cached View differs from uncached\n got: %q\nwant: %q", step, phase, got, want)
			}
		}
	}

	check("first frame", 120)
	m.Query = "01"
	m.refresh()
	check("after the Query changes", 120)
	check("after the window narrows", 50)
	check("after the window widens again", 120)
	hosts[0].Name = "web-01.renamed.example.com"
	m.refresh()
	check("after a Host's name changes", 120)
}
