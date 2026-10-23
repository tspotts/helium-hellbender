package picker

import (
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// inventoryHost is tiledHost plus a small inventory Source whose tile is far
// narrower than the others.
func inventoryHost() model.Host {
	h := tiledHost()
	h.Sources = append(h.Sources, model.Provenance{Source: "inv", SourceType: "inventory", Scope: "s",
		Attributes: map[string]string{"a": "1"}})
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
	// chef's widest line is its 23-cell title (inner 23, tile 27); gcp's is
	// "environment production" (inner 22, tile 26).
	lines := viewLines(tiledHost(), 100, 40)
	want := "╭" + strings.Repeat("─", 25) + "╮ ╭" + strings.Repeat("─", 24) + "╮"
	if i := lineIndex(lines, want); i < 0 || !strings.HasPrefix(lines[i], "╭") {
		t.Fatalf("want left-aligned tile tops %q in:\n%s", want, strings.Join(lines, "\n"))
	}
}

func TestTilesThatDoNotFitAcrossFlowIntoALaterStrip(t *testing.T) {
	// chef (27) + gcp (28) + gaps fill 56 of 60 cells; inventory (15) does not fit.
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
	// chef is 8 lines tall and gcp 13; both bottoms land on one line.
	lines := viewLines(tiledHost(), 100, 40)
	i := lineIndex(lines, "╯ ╰")
	if i < 0 || !strings.HasPrefix(lines[i], "╰") {
		t.Fatalf("want both bottom borders on one line:\n%s", strings.Join(lines, "\n"))
	}
}

func TestALaterStripIsDrawnOnlyAtItsMinimumHeightAndTheFirstNeverShrinks(t *testing.T) {
	// The first strip needs 14 lines and the inventory strip 6, so the tile
	// budget (height-7 with five Hosts) is 19 at height 26 and 20 at height 27.
	out := strings.Join(viewLines(inventoryHost(), 60, 26), "\n")
	if strings.Contains(out, "INVENTORY") || !strings.Contains(out, "+1 more sources") {
		t.Errorf("h=26: want an Overflow line instead of the second strip:\n%s", out)
	}
	if strings.Contains(out, "more fields") || !strings.Contains(out, "zone us-central1-a") {
		t.Errorf("h=26: the first strip must keep all its rows:\n%s", out)
	}
	out = strings.Join(viewLines(inventoryHost(), 60, 27), "\n")
	if !strings.Contains(out, "INVENTORY") || strings.Contains(out, "more sources") {
		t.Errorf("h=27: want the second strip:\n%s", out)
	}
}

func TestTheOverflowLineIsKeptEvenWhenTheFirstStripFillsTheBudget(t *testing.T) {
	// A tile budget of 14 (height 21) is exactly what the first strip needs:
	// it gives up one row so the cut-off inventory tile is still reported.
	out := strings.Join(viewLines(inventoryHost(), 60, 21), "\n")
	if strings.Contains(out, "INVENTORY") || !strings.Contains(out, "+1 more sources") {
		t.Errorf("want the Overflow line:\n%s", out)
	}
}
