package picker

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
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

// layoutKey must cover every field of tile and tileRow: a field it leaves out
// would serve a stale layout when only that field changes. Adding a field fails
// the count check; extend layoutKey and this test together.
func TestLayoutKeyCoversEveryTileField(t *testing.T) {
	if n := reflect.TypeOf(tile{}).NumField(); n != 5 {
		t.Fatalf("tile has %d fields, layoutKey covers 5: extend layoutKey and this test", n)
	}
	if n := reflect.TypeOf(tileRow{}).NumField(); n != 6 {
		t.Fatalf("tileRow has %d fields, layoutKey covers 6: extend layoutKey and this test", n)
	}
	base := func() tile {
		return tile{Source: "s", Type: "t", Scope: "c", Rows: []tileRow{{Field: "f", Value: "v", Pairs: [][2]string{{"k", "x"}}}}}
	}
	key := func(tl tile) string {
		return layoutKey([]tile{tl}, 80, 20, settings.TileFlowStrips, "q", settings.DefaultHighlight)
	}
	want := key(base())
	for name, change := range map[string]func(*tile){
		"Source":  func(tl *tile) { tl.Source = "S" },
		"Type":    func(tl *tile) { tl.Type = "T" },
		"Scope":   func(tl *tile) { tl.Scope = "C" },
		"Stale":   func(tl *tile) { tl.Stale = true },
		"Field":   func(tl *tile) { tl.Rows[0].Field = "F" },
		"Value":   func(tl *tile) { tl.Rows[0].Value = "V" },
		"Values":  func(tl *tile) { tl.Rows[0].Values = []string{"a", "b"} },
		"Address": func(tl *tile) { tl.Rows[0].Address = true },
		"Boxed":   func(tl *tile) { tl.Rows[0].Boxed = true },
		"Pairs":   func(tl *tile) { tl.Rows[0].Pairs[0][1] = "y" },
	} {
		tl := base()
		change(&tl)
		if key(tl) == want {
			t.Errorf("layoutKey ignores %s", name)
		}
	}
}

// Scrolling the Completion box previews each Choice in the Host list, and the
// tiles must highlight the Preview, not the Query as typed.
func TestScrollingCompletionHighlightsThePreviewInTheTiles(t *testing.T) {
	var hs []model.Host
	for _, name := range []string{"one", "two", "three"} {
		hs = append(hs, model.Host{Name: "host-" + name, Sources: []model.Provenance{{
			Source: "gcp", SourceType: "gcp", Scope: "p",
			Rows: []model.Row{{Label: "tag", Values: model.Values{"alpha", "bravo", "charlie"}}}}}})
	}
	m := completing(hs, "tag:")
	m.Options.Highlight = settings.HighlightAmber
	m = press(m, KeyTab)
	if !m.complete.open {
		t.Fatal("box did not open")
	}
	for range 4 {
		fresh := m
		fresh.layouts = nil
		if got, want := m.View(120, 30), fresh.View(120, 30); got != want {
			t.Fatalf("Choice %q: cached tiles differ from uncached (stale highlight)", m.complete.selected().Term)
		}
		m = press(m, KeyDown)
	}
}
