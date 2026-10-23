package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

func TestTilesDrawNoSourceScopeTitleAndKeepABlankLineUnderTheBadge(t *testing.T) {
	for _, flow := range []settings.TileFlow{settings.TileFlowStrips, settings.TileFlowColumns, settings.TileFlowPackedColumns} {
		for _, c := range flowCases {
			t.Run(fmt.Sprintf("flow%d/%s", flow, c.name), func(t *testing.T) {
				lines := flowLines(tiledHost(), flow, c.layout, 120, 40)
				out := strings.Join(lines, "\n")
				for _, title := range []string{"chef / chef.example.com", "gcp / proj"} {
					if strings.Contains(out, title) {
						t.Errorf("tile title %q is drawn:\n%s", title, out)
					}
				}
				b := lineIndex(lines, "│  CHEF")
				if b < 0 {
					t.Fatalf("no chef Tile badge:\n%s", out)
				}
				if strings.Contains(lines[b+1], "environment") || !strings.Contains(lines[b+2], "environment") {
					t.Errorf("chef rows do not start two lines under the badge, after one blank line:\n%s", out)
				}
			})
		}
	}
}
