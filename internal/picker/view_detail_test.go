package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// aliasedHost is tiledHost under an FQDN with the aliases the merge gives such
// a Host: its short name, and a name another Source uses for it.
func aliasedHost() model.Host {
	h := named("web-01.example.com")
	h.Aliases = []string{"web-01", "w1"}
	return h
}

// detailLines is the stripped View of a picker in layout l over hs, with the
// Selection on the first Host, without the trailing empty line.
func detailLines(l settings.Layout, width, height int, hs ...model.Host) []string {
	m := New(fixedHosts(hs...), "")
	m.Options.Layout = l
	return strings.Split(strings.TrimRight(strip(m.View(width, height)), "\n"), "\n")
}

var bothLayouts = map[string]settings.Layout{"stacked": settings.LayoutStacked, "side-by-side": settings.LayoutSideBySide}

func TestTheHostListRowIsTheOnlyPlaceTheFQDNIsDrawnAndNoAliasIs(t *testing.T) {
	for name, layout := range bothLayouts {
		t.Run(name, func(t *testing.T) {
			lines := detailLines(layout, 120, 30, aliasedHost(), named("web-02.example.com"))
			out := strings.Join(lines, "\n")
			if n := strings.Count(out, "web-01"); n != 1 {
				t.Errorf("web-01 is drawn %d times, want once, in its Host list row:\n%s", n, out)
			}
			for _, s := range []string{"w1", "aka"} {
				if strings.Contains(out, s) {
					t.Errorf("an alias is drawn (%q):\n%s", s, out)
				}
			}
		})
	}
}

func TestTheHostDetailStartsWithATileTopBorder(t *testing.T) {
	hs := []model.Host{aliasedHost(), named("web-02.example.com")}
	t.Run("stacked", func(t *testing.T) {
		// the two Host list rows, the blank separator, then the first tile
		lines := detailLines(settings.LayoutStacked, 120, 30, hs...)
		sel := lineIndex(lines, "▌ web-01.example.com")
		if sel < 0 || !strings.HasPrefix(lines[sel+1], "  web-02.example.com") || lines[sel+2] != "" || !strings.HasPrefix(lines[sel+3], "╭") {
			t.Errorf("want a tile's top border right under the blank separator:\n%s", strings.Join(lines, "\n"))
		}
	})
	t.Run("side-by-side", func(t *testing.T) {
		lines := detailLines(settings.LayoutSideBySide, 120, 30, hs...)
		sel := lineIndex(lines, "▌ web-01.example.com")
		if sel < 0 || !strings.Contains(lines[sel], "│ ╭") {
			t.Errorf("want a tile's top border beside the first Host list row:\n%s", strings.Join(lines, "\n"))
		}
	})
}

func TestTheHostDetailOfAHostWithoutSourcesStartsWithTheNoSourcesLine(t *testing.T) {
	h := model.Host{Name: "web-01.example.com", Aliases: []string{"web-01", "w1"}}
	stacked := detailLines(settings.LayoutStacked, 120, 30, h)
	if sel := lineIndex(stacked, "▌ web-01.example.com"); sel < 0 || stacked[sel+1] != "" || stacked[sel+2] != "no sources" {
		t.Errorf("stacked: want the blank separator and then \"no sources\" under the Selection:\n%s", strings.Join(stacked, "\n"))
	}
	side := detailLines(settings.LayoutSideBySide, 120, 30, h)
	if sel := lineIndex(side, "▌ web-01.example.com"); sel < 0 || !strings.Contains(side[sel], "│ no sources") {
		t.Errorf("side-by-side: want \"no sources\" beside the Selection:\n%s", strings.Join(side, "\n"))
	}
}

func TestStackedGivesTheTilesEveryLineBelowTheBlankSeparator(t *testing.T) {
	// 80x19 with one Host leaves 16 body lines: the Selection, the blank
	// separator and 14 for the tiles, exactly the gcp tile's height, so its
	// last Tile row is drawn instead of being cut for an Overflow line.
	lines := detailLines(settings.LayoutStacked, 80, 19, named("web-01.example.com"))
	out := strings.Join(lines, "\n")
	if strings.Contains(out, "more fields") || !strings.Contains(out, "zone us-central1-a") {
		t.Errorf("the last Tile row was cut:\n%s", out)
	}
	if len(lines) != 19 || !strings.HasPrefix(lines[2], "▌ web-01.example.com") || lines[3] != "" ||
		!strings.HasPrefix(lines[4], "╭") || !strings.HasPrefix(lines[17], "╰") || !strings.HasPrefix(lines[18], "enter: connect") {
		t.Errorf("want the Selection, the blank separator, 14 tile lines and the Key hints:\n%s", out)
	}
}

func TestSideBySideDrawsTheFirstTileTopBorderOnTheFirstVisibleHostListRow(t *testing.T) {
	var hs []model.Host
	for i := 1; i <= 8; i++ {
		hs = append(hs, named(fmt.Sprintf("a%d.example.com", i)))
	}
	m := New(fixedHosts(hs...), "")
	m.Options.Layout = settings.LayoutSideBySide
	m.Cursor = 7 // the list is scrolled: the first visible row is a2, not the Selection
	lines := strings.Split(strip(m.View(120, 10)), "\n")
	first := 2 // under the Query line and the Match count
	if !strings.HasPrefix(lines[first], "  a2.example.com") || !strings.Contains(lines[first], "│ ╭") || lineIndex(lines, "╭") != first {
		t.Errorf("want the first tile's top border on the first visible Host list row:\n%s", strings.Join(lines, "\n"))
	}
}
