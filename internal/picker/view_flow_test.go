package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// flowLines is the stripped View of a picker over five copies of h, drawing
// tiles in the given flow and layout.
func flowLines(h model.Host, flow settings.TileFlow, layout settings.Layout, width, height int) []string {
	m := New(fixedHosts(h, h, h, h, h), "x")
	m.Options.TileFlow = flow
	m.Options.Layout = layout
	return strings.Split(strings.TrimRight(strip(m.View(width, height)), "\n"), "\n")
}

// flowCase is one Layout with the terminal height that gives the tiles a
// budget of 13 lines (stacked: height-7; side by side: height-3) and a width
// at which the pane is 60 cells wide when narrow, 100 when wide.
type flowCase struct {
	name   string
	layout settings.Layout
	height int // tile budget 13
}

var flowCases = []flowCase{
	{"stacked", settings.LayoutStacked, 20},
	{"side-by-side", settings.LayoutSideBySide, 16},
}

// narrowWidth is a terminal width at which the tile area is 60 cells wide.
func narrowWidth(l settings.Layout) int {
	if l == settings.LayoutSideBySide {
		return 60 + listPaneMinWidth + listPaneGap
	}
	return 60
}

// chefInvGcp is tiledHost with an inventory Source between chef (8 lines, 27
// wide) and gcp (13 lines, 28 wide); inventory is 6 lines and 15 wide.
func chefInvGcp() model.Host {
	h := inventoryHost()
	h.Sources = []model.Provenance{h.Sources[0], h.Sources[2], h.Sources[1]}
	return h
}

// manyHost is a Host with eight Sources of varied sizes (chef, gcp, inventory,
// aws, nagios, cmdb, vault, k8s).
func manyHost() model.Host {
	srcs := []model.Provenance{
		{Source: "chef", SourceType: "chef", Scope: "chef.example.com", Rows: modeltest.AttrRows(map[string]model.Values{
			"policy_group": {"stable"}, "last_run": {"4m ago"}, "policy": {"etsy-base"}, "run_list": {"recipe[base]"}})},
		{Source: "gcp", SourceType: "gcp", Scope: "etsy-prod-a",
			Addresses: []model.Address{{Kind: model.KindInternal, Value: "10.0.0.9"}, {Kind: model.KindExternal, Value: "34.1.2.3"}},
			Rows:      modeltest.RowsOf(map[string]model.Values{"zone": {"us-central1-a"}, "machine_type": {"n2-standard-16"}, "status": {"RUNNING"}, "preemptible": {"false"}}, "team=storage", "cluster=db", "tier=backend", "owner=sre")},
		{Source: "inv", SourceType: "inventory", Scope: "s", Rows: modeltest.AttrRows(map[string]model.Values{"a": {"1"}})},
		{Source: "aws", SourceType: "aws", Scope: "us-west-2", Addresses: []model.Address{{Kind: model.KindInternal, Value: "172.16.4.2"}},
			Rows: modeltest.AttrRows(map[string]model.Values{"instance_id": {"i-0abc123def456"}, "type": {"m5.xlarge"}, "az": {"us-west-2c"}})},
		{Source: "nagios", SourceType: "monitoring", Scope: "mon-1", Rows: modeltest.AttrRows(map[string]model.Values{"state": {"OK"}})},
		{Source: "cmdb", SourceType: "cmdb", Scope: "global", Rows: modeltest.RowsOf(map[string]model.Values{"owner": {"payments-platform"}, "criticality": {"high"}, "ticket": {"CHG-20931"}, "notes": {"migrated from the legacy datacenter in the 2024 consolidation"}}, "service=checkout", "pci=true", "tier=1", "oncall=payments", "cost-center=4410")},
		{Source: "vault", SourceType: "secrets", Scope: "prod", Stale: true, Rows: modeltest.AttrRows(map[string]model.Values{"role": {"web"}})},
		{Source: "k8s", SourceType: "kubernetes", Scope: "gke-prod-1", Rows: modeltest.AttrRows(map[string]model.Values{
			"node": {"gke-prod-1-pool-a-7f3"}, "pool": {"pool-a"}, "version": {"1.31.2"}, "taints": {"none"}, "pods": {"37"}})},
	}
	return model.Host{Name: "many-001.example.com", Sources: srcs}
}

// tileDrawn is whether tile t's Tile badge appears in lines.
func tileDrawn(lines []string, t tile) bool {
	return lineIndex(lines, "│  "+strings.ToUpper(typeName(t))) >= 0
}

// drawnTilesOf is how many of h's tiles appear in lines, found by their Tile
// badges.
func drawnTilesOf(lines []string, h model.Host) int {
	n := 0
	for _, t := range sourceTiles(h) {
		if tileDrawn(lines, t) {
			n++
		}
	}
	return n
}

// drawnTiles is how many of manyHost's tiles appear in lines.
func drawnTiles(lines []string) int { return drawnTilesOf(lines, manyHost()) }

func TestTileFlowDefaultsToStrips(t *testing.T) {
	if New(fixedHosts(), "").Options.TileFlow != settings.TileFlowStrips {
		t.Errorf("default flow is not strips")
	}
}

func TestColumnsDrawAShortTileAtItsOwnHeightAndStartTheNextRightBelowIt(t *testing.T) {
	for _, c := range flowCases {
		t.Run(c.name, func(t *testing.T) {
			// A budget of 13 holds chef (7) and inventory (5) in the first column;
			// gcp (13) does not fit under them and starts the second.
			lines := flowLines(chefInvGcp(), settings.TileFlowColumns, c.layout, 100, c.height)
			out := strings.Join(lines, "\n")
			chef, inv, gcp := lineIndex(lines, "│  CHEF"), lineIndex(lines, "│  INVENTORY"), lineIndex(lines, "│  GCP")
			if chef < 0 || inv < 0 || gcp != chef {
				t.Fatalf("want chef and gcp side by side, inventory below chef:\n%s", out)
			}
			if inv-chef != 7 {
				t.Errorf("inventory starts %d lines below chef's badge, want 7 (directly under its 7 lines):\n%s", inv-chef, out)
			}
			// Inventory's own five lines: top border, badge, blank, one row, bottom.
			if want := "╰" + strings.Repeat("─", 13) + "╯"; inv+3 >= len(lines) || !strings.Contains(lines[inv+3], want) {
				t.Errorf("want inventory's bottom border three lines below its badge:\n%s", out)
			}
			if strings.Contains(out, "more sources") || strings.Contains(out, "more fields") {
				t.Errorf("nothing was cut:\n%s", out)
			}
		})
	}
}

func TestColumnsLeaveOutTilesThatDoNotFitAcrossAndCountThem(t *testing.T) {
	for _, c := range flowCases {
		t.Run(c.name, func(t *testing.T) {
			// chef (27), gcp (28) and inventory (15) need three columns, 72 cells.
			lines := flowLines(inventoryHost(), settings.TileFlowColumns, c.layout, narrowWidth(c.layout), c.height)
			out := strings.Join(lines, "\n")
			if lineIndex(lines, "│  CHEF") < 0 || lineIndex(lines, "│  GCP") < 0 {
				t.Errorf("chef and gcp should be drawn:\n%s", out)
			}
			if strings.Contains(out, "INVENTORY") || !strings.Contains(out, "+1 more sources") {
				t.Errorf("want inventory counted in the Overflow line:\n%s", out)
			}
		})
	}
}

func TestColumnsNeverReorder(t *testing.T) {
	for _, c := range flowCases {
		t.Run(c.name, func(t *testing.T) {
			// With a budget of 14 inventory would fit under chef, but it is the
			// last tile and columns never go back to an earlier one.
			lines := flowLines(inventoryHost(), settings.TileFlowColumns, c.layout, narrowWidth(c.layout), c.height+1)
			out := strings.Join(lines, "\n")
			if strings.Contains(out, "INVENTORY") || !strings.Contains(out, "+1 more sources") {
				t.Errorf("want inventory left out, not backfilled:\n%s", out)
			}
		})
	}
}

func TestColumnsLeaveOutEveryTileAfterOneThatDoesNotFit(t *testing.T) {
	// The third column does not fit across, so nothing after it is placed
	// either, even a tile narrow enough to.
	h := manyHost()
	lines := flowLines(h, settings.TileFlowColumns, settings.LayoutStacked, 60, 25)
	out := strings.Join(lines, "\n")
	tiles := sourceTiles(h)
	seenGap := false
	for _, tl := range tiles {
		drawn := tileDrawn(lines, tl)
		if seenGap && drawn {
			t.Fatalf("%s is drawn after a tile was left out:\n%s", tl.Source, out)
		}
		seenGap = seenGap || !drawn
	}
	if !seenGap {
		t.Fatalf("want some tiles left out at 60x25:\n%s", out)
	}
}

func TestPackedColumnsPlaceALaterSmallTileInTheGapUnderAnEarlierColumn(t *testing.T) {
	for _, c := range flowCases {
		t.Run(c.name, func(t *testing.T) {
			// Same host as the columns test above, one line more budget: gcp (13)
			// is placed before inventory, and the 13-line balanced height leaves
			// inventory room under chef.
			lines := flowLines(inventoryHost(), settings.TileFlowPackedColumns, c.layout, narrowWidth(c.layout), c.height+1)
			out := strings.Join(lines, "\n")
			chef, gcp, inv := lineIndex(lines, "│  CHEF"), lineIndex(lines, "│  GCP"), lineIndex(lines, "│  INVENTORY")
			if chef < 0 || gcp != chef || inv-chef != 7 {
				t.Fatalf("want gcp beside chef and inventory directly under chef:\n%s", out)
			}
			if strings.Contains(out, "more sources") {
				t.Errorf("nothing was left out:\n%s", out)
			}
		})
	}
}

func TestPackedColumnsCountATileThatFitsNowhere(t *testing.T) {
	for _, c := range flowCases {
		t.Run(c.name, func(t *testing.T) {
			// A budget of 11 cannot hold inventory under chef (7+5), and a
			// third column does not fit across 60 cells.
			lines := flowLines(inventoryHost(), settings.TileFlowPackedColumns, c.layout, narrowWidth(c.layout), c.height-2)
			out := strings.Join(lines, "\n")
			if strings.Contains(out, "INVENTORY") || !strings.Contains(out, "+1 more sources") {
				t.Errorf("want inventory counted in the Overflow line:\n%s", out)
			}
		})
	}
}

// manyLines renders h as the only Host in the list, which leaves the tiles the
// most room a terminal of that size can give them.
func manyLines(h model.Host, flow settings.TileFlow, width, height int) []string {
	m := New(fixedHosts(h), "x")
	m.Options.TileFlow = flow
	m.Options.Layout = settings.LayoutStacked
	return strings.Split(strings.TrimRight(strip(m.View(width, height)), "\n"), "\n")
}

// withoutSource is h with the Source named src dropped.
func withoutSource(h model.Host, src string) model.Host {
	var kept []model.Provenance
	for _, s := range h.Sources {
		if s.Source != src {
			kept = append(kept, s)
		}
	}
	h.Sources = kept
	return h
}

// columnsOnTopRow is how many tiles start on the first row of the tile area.
func columnsOnTopRow(lines []string) (top, n int) {
	for i, l := range lines {
		if c := strings.Count(l, "╭"); c > 0 {
			return i, c
		}
	}
	return -1, 0
}

func TestPackedColumnsUseThreeColumnsAndCountTheTileThatFitsNowhere(t *testing.T) {
	// cmdb is 49 cells wide: no height places it beside two other columns, so
	// the flow balances nothing and the Overflow line counts it. Height 35 is
	// the tallest that still gives three columns: from 36 up the flow balances
	// into two.
	lines := manyLines(manyHost(), settings.TileFlowPackedColumns, 100, 35)
	out := strings.Join(lines, "\n")
	if _, n := columnsOnTopRow(lines); n != 3 {
		t.Errorf("%d columns, want 3:\n%s", n, out)
	}
	if drawnTiles(lines) != 7 || lineIndex(lines, "+1 more sources") < 0 {
		t.Errorf("want seven tiles and +1 more sources:\n%s", out)
	}
}

func TestPackedColumnsBalanceToSimilarHeightWhenEveryTileFits(t *testing.T) {
	lines := manyLines(withoutSource(manyHost(), "cmdb"), settings.TileFlowPackedColumns, 100, 40)
	out := strings.Join(lines, "\n")
	if strings.Contains(out, "more sources") {
		t.Fatalf("want every tile drawn:\n%s", out)
	}
	start, _ := columnsOnTopRow(lines)
	end := lineIndex(lines, "enter: connect")
	// The 31-line budget is not used up: the smallest height that places every
	// tile is gcp (19 lines) with vault (7) under it.
	if end-start > 26 {
		t.Errorf("tile area is %d lines tall, want the columns balanced:\n%s", end-start, out)
	}
}

func TestPackedColumnsShowMoreTilesThanColumnsWhenSpaceIsTight(t *testing.T) {
	cols := drawnTiles(manyLines(manyHost(), settings.TileFlowColumns, 60, 25))
	packed := drawnTiles(manyLines(manyHost(), settings.TileFlowPackedColumns, 60, 25))
	if packed <= cols {
		t.Errorf("packed-columns drew %d tiles, columns %d", packed, cols)
	}
}

func TestBothFlowsCutATileTallerThanTheBudget(t *testing.T) {
	for _, flow := range []settings.TileFlow{settings.TileFlowColumns, settings.TileFlowPackedColumns} {
		for _, c := range flowCases {
			t.Run(fmt.Sprintf("%d/%s", flow, c.name), func(t *testing.T) {
				// A budget of 7 holds chef whole; gcp (13) is cut to it.
				lines := flowLines(tiledHost(), flow, c.layout, 100, c.height-6)
				out := strings.Join(lines, "\n")
				gcp := lineIndex(lines, "│  GCP")
				if !strings.Contains(out, "more fields") || gcp < 0 {
					t.Fatalf("want gcp cut with an Overflow line of fields:\n%s", out)
				}
				bottom := gcp
				for !strings.Contains(lines[bottom], "╰") {
					bottom++
				}
				if got := bottom - gcp + 2; got > 7 {
					t.Errorf("gcp is %d lines tall, budget is 7:\n%s", got, out)
				}
			})
		}
	}
}

func TestBothFlowsKeepToTheHeightAndTheMinimumTileHeight(t *testing.T) {
	hosts := map[string]model.Host{"many": manyHost(), "many fields": manyFieldsHost(), "tiled": tiledHost()}
	for name, h := range hosts {
		for _, flow := range []settings.TileFlow{settings.TileFlowColumns, settings.TileFlowPackedColumns} {
			for _, layout := range []settings.Layout{settings.LayoutStacked, settings.LayoutSideBySide, settings.LayoutAuto} {
				for _, width := range []int{20, 40, 60, 100, 140} {
					for height := 1; height <= 50; height++ {
						m := New(fixedHosts(h, h, h, h, h), "x")
						m.Options.TileFlow, m.Options.Layout = flow, layout
						lines := strings.Split(strings.TrimRight(strip(m.View(width, height)), "\n"), "\n")
						if len(lines) > height {
							t.Fatalf("%s flow=%d layout=%d w=%d h=%d: %d lines", name, flow, layout, width, height, len(lines))
						}
						// Every fixture tile has rows, so a drawn tile is at least
						// tileMinHeight lines: from the first top border to the last
						// bottom border is no less.
						first, last := lineIndex(lines, "╭"), -1
						for i, l := range lines {
							if strings.Contains(l, "╰") {
								last = i
							}
						}
						if first >= 0 && last >= 0 && last-first+1 < tileMinHeight && drawnTilesOf(lines, h) > 0 {
							t.Fatalf("%s flow=%d layout=%d w=%d h=%d: tiles only %d lines tall:\n%s", name, flow, layout, width, height, last-first+1, strings.Join(lines, "\n"))
						}
					}
				}
			}
		}
	}
}

func TestAutoReflowsTheTilesOnEveryFrame(t *testing.T) {
	for _, flow := range []settings.TileFlow{settings.TileFlowColumns, settings.TileFlowPackedColumns} {
		for _, tc := range []struct {
			width  int
			layout settings.Layout
		}{{99, settings.LayoutStacked}, {100, settings.LayoutSideBySide}, {99, settings.LayoutStacked}} {
			auto := flowLines(manyHost(), flow, settings.LayoutAuto, tc.width, 40)
			want := flowLines(manyHost(), flow, tc.layout, tc.width, 40)
			if strings.Join(auto, "\n") != strings.Join(want, "\n") {
				t.Errorf("flow=%d w=%d: auto differs from layout %d", flow, tc.width, tc.layout)
			}
		}
	}
}
