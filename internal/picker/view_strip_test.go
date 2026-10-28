package picker

import (
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
)

// inventoryHost is tiledHost plus a small inventory Source whose tile is far
// narrower than the others.
func inventoryHost() model.Host {
	h := tiledHost()
	h.Sources = append(h.Sources, model.Provenance{Source: "inv", SourceType: "inventory", Scope: "s",
		Rows: modeltest.AttrRows(map[string]model.Values{"a": {"1"}})})
	return h
}

// viewLines is the stripped View of a picker over five copies of h.
func viewLines(h model.Host, width, height int) []string {
	m := New(fixedHosts(h, h, h, h, h), "x")
	return strings.Split(strip(m.View(width, height)), "\n")
}

func lineIndex(lines []string, sub string) int {
	for i, l := range lines {
		if strings.Contains(l, sub) {
			return i
		}
	}
	return -1
}

func TestTilesAreAsWideAsTheirContentAndLeftAligned(t *testing.T) {
	// chef's widest line is "policy_group stable" (inner 19, tile 23); gcp's is
	// "environment production" (inner 22, tile 26).
	lines := viewLines(tiledHost(), 100, 40)
	want := "╭" + strings.Repeat("─", 21) + "╮ ╭" + strings.Repeat("─", 24) + "╮"
	if i := lineIndex(lines, want); i < 0 || !strings.HasPrefix(lines[i], "╭") {
		t.Fatalf("want left-aligned tile tops %q in:\n%s", want, strings.Join(lines, "\n"))
	}
}

func TestTilesThatDoNotFitAcrossFlowIntoALaterStrip(t *testing.T) {
	// chef (23) + gcp (26) + gaps fill 50 of 60 cells; inventory (15) does not fit.
	lines := viewLines(inventoryHost(), 60, 60)
	chef, gcp, inv := lineIndex(lines, "│  CHEF"), lineIndex(lines, "│  GCP"), lineIndex(lines, "│  INVENTORY")
	if chef < 0 || chef != gcp {
		t.Fatalf("chef and gcp should share the first strip:\n%s", strings.Join(lines, "\n"))
	}
	if inv <= chef || !strings.HasPrefix(lines[inv], "│  INVENTORY") {
		t.Fatalf("inventory should lead a strip below:\n%s", strings.Join(lines, "\n"))
	}
	if strings.Contains(strings.Join(lines, "\n"), "more sources") {
		t.Errorf("nothing was cut:\n%s", strings.Join(lines, "\n"))
	}
}

func TestTilesInOneStripShareAHeight(t *testing.T) {
	// chef is 7 lines tall and gcp 13; both bottoms land on one line.
	lines := viewLines(tiledHost(), 100, 40)
	i := lineIndex(lines, "╯ ╰")
	if i < 0 || !strings.HasPrefix(lines[i], "╰") {
		t.Fatalf("want both bottom borders on one line:\n%s", strings.Join(lines, "\n"))
	}
}

func TestALaterStripIsDrawnOnlyAtItsMinimumHeightAndTheFirstNeverShrinks(t *testing.T) {
	// The first strip needs 13 lines and the inventory strip 5, so the tile
	// budget (height-7 with five Hosts) is 17 at height 24 and 18 at height 25.
	out := strings.Join(viewLines(inventoryHost(), 60, 24), "\n")
	if strings.Contains(out, "INVENTORY") || !strings.Contains(out, "+1 more sources") {
		t.Errorf("h=24: want an Overflow line instead of the second strip:\n%s", out)
	}
	if strings.Contains(out, "more fields") || !strings.Contains(out, "zone us-central1-a") {
		t.Errorf("h=24: the first strip must keep all its rows:\n%s", out)
	}
	out = strings.Join(viewLines(inventoryHost(), 60, 25), "\n")
	if !strings.Contains(out, "INVENTORY") || strings.Contains(out, "more sources") {
		t.Errorf("h=25: want the second strip:\n%s", out)
	}
}

func TestTheOverflowLineIsKeptEvenWhenTheFirstStripFillsTheBudget(t *testing.T) {
	// A tile budget of 13 (height 20) is exactly what the first strip needs:
	// it gives up one row so the cut-off inventory tile is still reported.
	out := strings.Join(viewLines(inventoryHost(), 60, 20), "\n")
	if strings.Contains(out, "INVENTORY") || !strings.Contains(out, "+1 more sources") {
		t.Errorf("want the Overflow line:\n%s", out)
	}
}
