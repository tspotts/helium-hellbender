package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// flowTile is a chef Observation with n Attributes k1..kn, each valued with
// valueLen characters. Its tile needs a width of 2+2+valueLen+4 cells (key,
// gap, value, border and padding) and a height of n+2 lines.
func flowTile(scope string, n, valueLen int) model.Provenance {
	attrs := map[string]model.Values{}
	for i := 1; i <= n; i++ {
		attrs[fmt.Sprintf("k%d", i)] = model.Values{strings.Repeat("v", valueLen)}
	}
	return model.Provenance{Source: "chef", SourceType: "chef", Scope: scope, Attributes: attrs}
}

func flowModel(sources []model.Provenance, flow settings.TileFlow, layout settings.Layout) Model {
	m := hostModel(model.Host{Name: "web-01.example.com", Sources: sources}, "")
	m.Options.TileFlow = flow
	m.Options.Layout = layout
	return m
}

// cellBox is where a tile is drawn: its left column, top row, width and
// height in cells.
type cellBox struct{ x, y, w, h int }

func (b cellBox) bottom() int { return b.y + b.h - 1 }

// boxOf finds the tile with the Tile title title on the screen.
func (s *tviewSession) boxOf(title string) cellBox {
	s.t.Helper()
	row, col, ok := s.locate(title)
	if !ok {
		s.t.Fatalf("%q is not on the screen:\n%s", title, s.screen())
	}
	lines := s.lines()
	b := cellBox{y: row}
	runes := []rune(lines[row])
	for x := col; x >= 0; x-- { // the title is set into the top border, right of its corner
		if runes[x] == '┌' {
			b.x = x
			break
		}
	}
	for i, r := range runes[b.x:] {
		if r == '┐' {
			b.w = i + 1
			break
		}
	}
	for y := row; y < len(lines); y++ {
		if r := []rune(lines[y]); b.x < len(r) && r[b.x] == '└' {
			b.h = y - row + 1
			break
		}
	}
	if b.w == 0 || b.h == 0 {
		s.t.Fatalf("tile %q has no closed border:\n%s", title, s.screen())
	}
	return b
}

// gapSources are a one-row tile, a tall one and a smaller one that can drop
// into the gap under the first when the pane is short.
func gapSources() []model.Provenance {
	return []model.Provenance{flowTile("a", 1, 12), flowTile("b", 7, 12), flowTile("c", 1, 6)}
}

func TestTviewStripsPutTilesSideBySideAtTheirOwnWidthSharingTheStripsHeight(t *testing.T) {
	for _, layout := range []settings.Layout{settings.LayoutStacked, settings.LayoutSideBySide} {
		// The Tile flow is left unset: strips is the default.
		m := hostModel(model.Host{Name: "web-01.example.com", Sources: gapSources()}, "")
		m.Options.Layout = layout
		s := startTview(t, m, 120, 30)
		a, b, c := s.boxOf("chef · a"), s.boxOf("chef · b"), s.boxOf("chef · c")
		if a.y != b.y || b.y != c.y || !(a.x < b.x && b.x < c.x) {
			t.Errorf("layout %d: tiles not in one strip: a=%+v b=%+v c=%+v\n%s", layout, a, b, c, s.screen())
		}
		if a.w != 20 || b.w != 20 || c.w != 14 {
			t.Errorf("layout %d: widths %d, %d, %d, want 20, 20, 14 (what the content needs)", layout, a.w, b.w, c.w)
		}
		if a.h != 9 || b.h != 9 || c.h != 9 {
			t.Errorf("layout %d: heights %d, %d, %d, want the strip's tallest, 9", layout, a.h, b.h, c.h)
		}
		if b.x != a.x+a.w+1 {
			t.Errorf("layout %d: b starts at %d, want one gap column after a (%d)", layout, b.x, a.x+a.w+1)
		}
	}
}

func TestTviewStripsContinueInAFurtherStripBelowWhenTilesDoNotFitAcross(t *testing.T) {
	// Each tile is 28 wide; two fit in the 72 column pane, three do not.
	sources := []model.Provenance{flowTile("s1", 1, 20), flowTile("s2", 1, 20), flowTile("s3", 1, 20)}
	s := startTview(t, flowModel(sources, settings.TileFlowStrips, settings.LayoutSideBySide), 120, 30)
	s1, s2, s3 := s.boxOf("chef · s1"), s.boxOf("chef · s2"), s.boxOf("chef · s3")
	if s1.y != s2.y || s3.y != s1.bottom()+1 || s3.x != s1.x {
		t.Errorf("want s1 and s2 in a strip and s3 at the start of the next: %+v %+v %+v\n%s", s1, s2, s3, s.screen())
	}
}

func TestTviewColumnsStackTilesWithNoGapRowsAtExactlyTheSizeTheirContentNeeds(t *testing.T) {
	for _, flow := range []settings.TileFlow{settings.TileFlowColumns, settings.TileFlowPackedColumns} {
		s := startTview(t, flowModel(gapSources(), flow, settings.LayoutSideBySide), 120, 30)
		a, b, c := s.boxOf("chef · a"), s.boxOf("chef · b"), s.boxOf("chef · c")
		// Packed-columns balances the columns, so only columns keeps one column here.
		if flow == settings.TileFlowColumns && (a.x != b.x || b.x != c.x || b.y != a.bottom()+1 || c.y != b.bottom()+1) {
			t.Errorf("%v: want one column with no gap rows: a=%+v b=%+v c=%+v\n%s", flow, a, b, c, s.screen())
		}
		if a.w != 20 || b.w != 20 || c.w != 14 {
			t.Errorf("%v: widths %d, %d, %d, want 20, 20, 14 (a narrower tile is not widened to its column)", flow, a.w, b.w, c.w)
		}
		if a.h != 3 || b.h != 9 || c.h != 3 {
			t.Errorf("%v: heights %d, %d, %d, want 3, 9, 3 (the Tile title costs no row)", flow, a.h, b.h, c.h)
		}
	}
}

func TestTviewColumnsStartANewColumnInOrderWhenTheNextTileDoesNotFitBelow(t *testing.T) {
	// 120x14 leaves the pane 11 lines: a (3) then b (9) does not fit under it.
	s := startTview(t, flowModel(gapSources(), settings.TileFlowColumns, settings.LayoutSideBySide), 120, 14)
	a, b, c := s.boxOf("chef · a"), s.boxOf("chef · b"), s.boxOf("chef · c")
	if a.y != b.y || b.y != c.y || !(a.x < b.x && b.x < c.x) {
		t.Errorf("want a, b, c in three columns in order: a=%+v b=%+v c=%+v\n%s", a, b, c, s.screen())
	}
	if b.x != a.x+a.w+1 || c.x != b.x+b.w+1 {
		t.Errorf("columns are not one gap apart: a=%+v b=%+v c=%+v", a, b, c)
	}
}

func TestTviewPackedColumnsLetASmallerLaterTileDropIntoAGapUnderAnEarlierColumn(t *testing.T) {
	s := startTview(t, flowModel(gapSources(), settings.TileFlowPackedColumns, settings.LayoutSideBySide), 120, 14)
	a, b, c := s.boxOf("chef · a"), s.boxOf("chef · b"), s.boxOf("chef · c")
	if c.x != a.x || c.y != a.bottom()+1 {
		t.Errorf("want c under a: a=%+v c=%+v\n%s", a, c, s.screen())
	}
	if b.y != a.y || b.x != a.x+a.w+1 {
		t.Errorf("want b in a column of its own beside a: a=%+v b=%+v", a, b)
	}
}

func TestTviewTilesAreInTheOrderTheHostListsThemInEveryFlow(t *testing.T) {
	// The merged Host lists its Observations in tile order (internal/merge);
	// the Host detail keeps that order.
	var sources []model.Provenance
	var titles []string
	for _, c := range []struct{ source, typ, scope string }{
		{"inv", "inventory", "dc1"}, {"chef", "chef", "prod"}, {"gcp-a", "gcp", "p1"}, {"gcp-b", "gcp", "p1"}, {"relbase", "relbase", "r"},
	} {
		sources = append(sources, model.Provenance{Source: c.source, SourceType: c.typ, Scope: c.scope,
			Attributes: map[string]model.Values{"k": {"v"}}})
		titles = append(titles, c.source+" · "+c.scope)
	}
	for _, flow := range []settings.TileFlow{settings.TileFlowStrips, settings.TileFlowColumns, settings.TileFlowPackedColumns} {
		s := startTview(t, flowModel(sources, flow, settings.LayoutSideBySide), 120, 14)
		prev := cellBox{x: -1, y: -1}
		for _, title := range titles {
			b := s.boxOf(title)
			after := b.y > prev.y || (b.y == prev.y && b.x > prev.x) // strips read across then down
			if flow != settings.TileFlowStrips {
				after = b.x > prev.x || (b.x == prev.x && b.y > prev.y) // columns read down then across
			}
			if !after {
				t.Errorf("%v: %q at %+v is not after the previous tile %+v\n%s", flow, title, b, prev, s.screen())
			}
			prev = b
		}
	}
}

func TestTviewStripsIsTheDefaultTileFlow(t *testing.T) {
	m := func(set bool, flow settings.TileFlow) Model {
		mm := hostModel(model.Host{Name: "web-01.example.com", Sources: gapSources()}, "")
		if set {
			mm.Options.TileFlow = flow
		}
		return mm
	}
	def := startTview(t, m(false, 0), 120, 14).screen()
	if strips := startTview(t, m(true, settings.TileFlowStrips), 120, 14).screen(); def != strips {
		t.Errorf("unset differs from strips:\n%s\n---\n%s", def, strips)
	}
	if columns := startTview(t, m(true, settings.TileFlowColumns), 120, 14).screen(); def == columns {
		t.Errorf("unset draws as columns:\n%s", def)
	}
}

func flowFixtureHost() model.Host {
	stale := relbaseHost().Sources[0]
	stale.Stale = true
	return model.Host{Name: "web-01.example.com", Sources: []model.Provenance{
		inventoryTileHost().Sources[0], chefTileHost().Sources[0], gcpTileHost().Sources[0], stale,
	}}
}

func TestTviewGoldenTileFlows(t *testing.T) {
	for _, flow := range []settings.TileFlow{settings.TileFlowStrips, settings.TileFlowColumns, settings.TileFlowPackedColumns} {
		for _, c := range []struct {
			layout string
			l      settings.Layout
			w, h   int
		}{{"stacked", settings.LayoutStacked, 80, 34}, {"side-by-side", settings.LayoutSideBySide, 120, 26}} {
			t.Run(flow.String()+"-"+c.layout, func(t *testing.T) {
				m := hostModel(flowFixtureHost(), "")
				m.Options.TileFlow, m.Options.Layout = flow, c.l
				s := startTview(t, m, c.w, c.h)
				checkGolden(t, "tview-flow-"+flow.String()+"-"+c.layout+".txt",
					goldenChrome(s, flow.String()+" Tile flow in the "+c.layout+" Layout", c.w, c.h))
			})
		}
	}
}

func TestFlowTilesSaysHowManyAreLeftOutWhenALineIsSpareButNoTileFitsInIt(t *testing.T) {
	// Two 20x3 tiles in a pane 24 wide and 4 high: only the first fits across,
	// and the one spare line cannot hold another tile (paneTileMinHeight is 4),
	// so it carries the Overflow line.
	tiles := sourceTiles(model.Host{Sources: []model.Provenance{flowTile("a", 1, 12), flowTile("b", 1, 12)}})
	for _, flow := range []settings.TileFlow{settings.TileFlowStrips, settings.TileFlowColumns, settings.TileFlowPackedColumns} {
		l := flowTiles(tiles, 24, 4, flow)
		if len(l.placed) != 1 || l.hidden != 1 || !l.overflow || l.rows != 4 {
			t.Errorf("%v: placed %d, hidden %d, overflow %v, rows %d; want 1, 1, true, 4", flow, len(l.placed), l.hidden, l.overflow, l.rows)
		}
	}
}
