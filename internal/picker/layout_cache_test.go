package picker

import (
	"slices"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// cacheModel is the mixed fixture's picker with a Query that matches nothing in
// a tile, so a tick that changes only the Phase can reuse the layout.
func cacheModel(t *testing.T) Model {
	t.Helper()
	f := mixedFixture()
	f.query = "name:db"
	m := goldenModel(f, settings.HighlightPlasma, settings.LayoutSideBySide, 0)
	if m.layouts == nil {
		t.Fatal("New does not install a layout cache")
	}
	return m
}

func TestLayoutReusedWhenOnlyPhaseChanges(t *testing.T) {
	m := cacheModel(t)
	first := m.View(120, 30)
	built := m.layouts.builds
	if built == 0 {
		t.Fatal("first View built no layout")
	}
	for p := 1; p < 5; p++ {
		m.Phase = p
		m.View(120, 30)
	}
	if m.layouts.builds != built {
		t.Errorf("layout rebuilt %d times on Phase-only ticks, want 0", m.layouts.builds-built)
	}
	m.Phase = 0
	if got := m.View(120, 30); got != first {
		t.Error("cached frame differs from the first frame at the same Phase")
	}
}

func TestLayoutRebuiltWhenItsInputsChange(t *testing.T) {
	for _, c := range []struct {
		name   string
		change func(m *Model)
		width  int
		height int
	}{
		{"selection", func(m *Model) { m.Cursor = 0 }, 120, 30},
		{"window width", func(m *Model) {}, 100, 30},
		{"window height", func(m *Model) {}, 120, 20},
		{"query", func(m *Model) { m.Query = "name:db source:chef"; m.Caret = len(m.Query); m.refresh() }, 120, 30},
		{"tile flow", func(m *Model) { m.Options.TileFlow = settings.TileFlowPackedColumns }, 120, 30},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := cacheModel(t)
			m.View(120, 30)
			built := m.layouts.builds
			c.change(&m)
			m.View(c.width, c.height)
			if m.layouts.builds == built {
				t.Errorf("layout not rebuilt after the %s changed", c.name)
			}
		})
	}
}

// A Query that matches inside a tile colours it by Phase, but only the matched
// runs change: the layout is built once and the runs are drawn again per tick.
func TestLayoutReusedWhenTilesHaveMatches(t *testing.T) {
	f := mixedFixture()
	f.query = "second" // a value in the GCP tile's Attributes
	m := goldenModel(f, settings.HighlightPlasma, settings.LayoutSideBySide, 0)
	h, _ := m.Selected()
	q := search.Parse(m.Query)
	a := m.detail(h, 70, 28, q)
	built := m.layouts.builds
	m.Phase = 7
	if b := m.detail(h, 70, 28, q); slices.Equal(a, b) {
		t.Fatal("fixture has no match inside a tile, so Phase changes nothing in the detail")
	}
	if m.layouts.builds != built {
		t.Error("layout rebuilt on a Phase-only tick with a match inside a tile")
	}
}

// Whatever the cache serves is what an uncached View draws: every Highlight
// style, both Layouts, both fixtures, one Model ticking through the Phases.
func TestCachedFramesMatchUncached(t *testing.T) {
	for _, f := range []goldenFixture{reporterFixture(), mixedFixture()} {
		for hs := settings.HighlightUnderline; hs.String() != ""; hs++ {
			for _, l := range goldenLayouts {
				m := goldenModel(f, hs, l.layout, 0)
				for phase := 0; phase < 12; phase++ {
					m.Phase = phase
					fresh := m
					fresh.layouts = nil
					if got, want := m.View(l.width, l.height), fresh.View(l.width, l.height); got != want {
						t.Fatalf("%s %s %s phase %d: cached frame differs from uncached", f.name, hs, l.name, phase)
					}
				}
			}
		}
	}
}
