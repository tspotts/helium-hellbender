package picker

import (
	"math"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// fixtureTiles is every tile of the mixed fixture's Hosts: GCP with a Labels
// box, Chef, inventory, and a stale Relbase with an Attribute group.
func fixtureTiles() []tile {
	var out []tile
	for _, h := range mixedFixture().hosts {
		out = append(out, sourceTiles(h)...)
	}
	return out
}

// hlOf is the hlFunc that marks m's Query matches in a tile value.
func hlOf(m Model) hlFunc {
	q := search.Parse(m.Query)
	return func(f search.Field, value string, room int) string {
		return m.highlight(value, q.Highlight(value, f), room)
	}
}

// Measuring a tile takes no Highlight, so an animation tick that changes only
// the colour has nothing to re-measure; the height it reports is still the
// height the tile is drawn at with no limit.
func TestTileHeightIsTheHeightItIsDrawnAt(t *testing.T) {
	m := goldenModel(mixedFixture(), settings.HighlightPlasma, settings.LayoutStacked, 0)
	hl := hlOf(m)
	for _, tl := range fixtureTiles() {
		for _, w := range []int{tileWidth(tl), 40, 30, 22, 14} {
			if got, want := tileHeight(tl, w), len(tileBody(tl, w, math.MaxInt, hl))+2; got != want {
				t.Errorf("%s tile, width %d: tileHeight = %d, drawn %d lines", tl.Source, w, got, want)
			}
		}
	}
}

// The counted height holds for boxed rows at every width, down to ones too
// narrow for the box's own text, and for a box with nothing in it.
func TestTileHeightOfBoxedRowsAtSmallWidths(t *testing.T) {
	m := goldenModel(mixedFixture(), settings.HighlightPlasma, settings.LayoutStacked, 0)
	hl := hlOf(m)
	tl := tile{Source: "gcp", Type: "gcp", Scope: "proj", Rows: []tileRow{
		{Field: "name", Value: "a-fairly-long-attribute-value"},
		{Field: labelsField, Boxed: true, Pairs: [][2]string{{"team", "storage"}, {"a-long-label-key", "a-long-label-value"}}},
		{Field: "empty", Boxed: true},
	}}
	for w := 1; w <= 50; w++ {
		if got, want := tileHeight(tl, w), len(tileBody(tl, w, math.MaxInt, hl))+2; got != want {
			t.Errorf("width %d: tileHeight = %d, drawn %d lines", w, got, want)
		}
	}
}

// A tile's rows that the budget cuts off are not drawn, so they are not coloured.
func TestTileBodyOnlyDrawsTheRowsItShows(t *testing.T) {
	var big tile
	for _, tl := range fixtureTiles() {
		if tl.Source == "gcp" {
			big = tl
			break
		}
	}
	calls := 0
	hl := func(search.Field, string, int) string { calls++; return "" }
	body := tileBody(big, tileWidth(big), 9, hl)
	if !strings.Contains(strings.Join(body, "\n"), "more fields") {
		t.Fatalf("budget 9 should cut the tile's rows:\n%s", strings.Join(body, "\n"))
	}
	if all := len(big.Rows); calls >= all {
		t.Errorf("hl ran %d times for a tile of %d rows with some cut off", calls, all)
	}
}

// The tiles follow the Selection and the window: moving the Selection draws the
// next Host's tiles, and no line passes a narrower window.
func TestTilesFollowSelectionAndWindow(t *testing.T) {
	m := goldenModel(mixedFixture(), settings.HighlightPlasma, settings.LayoutSideBySide, 0)
	m.Cursor = 0
	first := ansi.Strip(m.View(120, 40))
	if !strings.Contains(first, "GCP") || !strings.Contains(first, "INVENTORY") {
		t.Errorf("Selection 0 should draw the GCP and inventory tiles:\n%s", first)
	}
	m.Cursor = 2
	if third := ansi.Strip(m.View(120, 40)); !strings.Contains(third, "GCP") || strings.Contains(third, "INVENTORY") {
		t.Errorf("Selection 2 should draw the GCP tile alone:\n%s", third)
	}
	for _, l := range strings.Split(m.View(70, 40), "\n") {
		if w := ansi.StringWidth(l); w > 70 {
			t.Errorf("a %d-cell line in a 70-cell window: %q", w, ansi.Strip(l))
		}
	}
}
