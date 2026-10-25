package picker

import (
	"testing"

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

// A Query that matches inside a tile colours it by Phase, so the layout is
// rebuilt on every tick rather than served stale.
func TestLayoutRebuiltOnPhaseWhenTileHasMatches(t *testing.T) {
	f := mixedFixture()
	f.query = "name:db source:gcp"
	m := goldenModel(f, settings.HighlightPlasma, settings.LayoutSideBySide, 0)
	a := m.View(120, 30)
	m.Phase = 7
	b := m.View(120, 30)
	if a == b {
		t.Fatal("fixture has no match inside a tile, so Phase changes nothing here")
	}
	fresh := m
	fresh.layouts = nil
	if b != fresh.View(120, 30) {
		t.Error("frame at Phase 7 differs from an uncached render")
	}
}
