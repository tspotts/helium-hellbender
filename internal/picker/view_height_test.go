package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/model/modeltest"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// manyFieldsHost has several Sources, each with many attributes.
func manyFieldsHost() model.Host {
	h := tiledHost()
	for i := range h.Sources {
		attrs := map[string]model.Values{}
		for j := 0; j < 30; j++ {
			attrs[fmt.Sprintf("%s.attr%02d", h.Sources[i].Source, j)] = model.Values{"value-" + strings.Repeat("x", 10*j%40)}
		}
		h.Sources[i].Rows = modeltest.AttrRows(attrs)
	}
	h.Sources = append(h.Sources, model.Provenance{Source: "inv", SourceType: "inventory", Scope: "s",
		Rows: modeltest.AttrRows(map[string]model.Values{"a": {"1"}})})
	return h
}

// longNameHost is tiledHost under a name wider than any terminal under test,
// so every Host list row has to be clipped.
func longNameHost() model.Host {
	return named(strings.Repeat("long-name-", 20) + "example.com")
}

func TestViewNeverExceedsHeightAndKeepsTheTopAndKeyHints(t *testing.T) {
	hosts := map[string]model.Host{"many fields": manyFieldsHost(), "long name": longNameHost(), "tiled": tiledHost()}
	for name, h := range hosts {
		for _, footer := range []string{"", "stale: gcp"} {
			for _, width := range []int{20, 40, 80, 100, 160} {
				for height := 1; height <= 50; height++ {
					m := New(fixedHosts(h, h, h, h, h), "x")
					m.Footer = footer
					out := strings.TrimRight(m.View(width, height), "\n")
					lines := strings.Split(out, "\n")
					if len(lines) > height {
						t.Fatalf("%s footer=%q w=%d h=%d: %d lines", name, footer, width, height, len(lines))
					}
					if !strings.HasPrefix(strip(lines[0]), "❯ ") {
						t.Fatalf("%s footer=%q w=%d h=%d: lost the query line:\n%s", name, footer, width, height, strip(out))
					}
					if height >= 4 { // match count and key hints
						if !strings.Contains(out, "5/5") || !strings.Contains(out, "enter: connect") {
							t.Fatalf("%s footer=%q w=%d h=%d: lost query, count or hints:\n%s", name, footer, width, height, strip(out))
						}
					}
				}
			}
		}
	}
}

func TestViewDropsTheMatchCountThenTheKeyHintsToKeepTheSelection(t *testing.T) {
	hs := []model.Host{named("host-0"), named("host-1"), named("host-2")}
	for name, layout := range map[string]settings.Layout{"stacked": settings.LayoutStacked, "side-by-side": settings.LayoutSideBySide} {
		for _, c := range []struct {
			height                  int
			selection, count, hints bool
		}{
			{1, false, false, false},
			{2, true, false, false},
			{3, true, false, true},
			{4, true, true, true},
		} {
			m := New(fixedHosts(hs...), "")
			m.Options.Layout = layout
			m.Cursor = 1
			v := strip(m.View(80, c.height))
			if got := strings.Contains(v, "▌ host-1"); got != c.selection {
				t.Errorf("%s h=%d: Selection drawn = %v, want %v:\n%s", name, c.height, got, c.selection, v)
			}
			if got := strings.Contains(v, "3/3"); got != c.count {
				t.Errorf("%s h=%d: Match count drawn = %v, want %v:\n%s", name, c.height, got, c.count, v)
			}
			if got := strings.Contains(v, "enter: connect"); got != c.hints {
				t.Errorf("%s h=%d: Key hints drawn = %v, want %v:\n%s", name, c.height, got, c.hints, v)
			}
			if !strings.HasPrefix(v, "❯ ") {
				t.Errorf("%s h=%d: Query line missing:\n%s", name, c.height, v)
			}
		}
	}
}

func TestViewKeepsTheSelectionInTheListWhenSpaceIsTight(t *testing.T) {
	var hs []model.Host
	for i := 0; i < 20; i++ {
		hs = append(hs, model.Host{Name: fmt.Sprintf("h%02d.example.com", i)})
	}
	m := New(fixedHosts(hs...), "")
	m.Cursor = 15
	for height := 4; height <= 12; height++ {
		if v := strip(m.View(80, height)); !strings.Contains(v, "▌ h15.example.com") {
			t.Fatalf("h=%d: selection missing:\n%s", height, v)
		}
	}
}

func TestViewGivesUpTileRowsBeforeTheHostList(t *testing.T) {
	m := New(fixedHosts(manyFieldsHost(), manyFieldsHost(), manyFieldsHost(), manyFieldsHost()), "")
	v := strip(m.View(100, 24))
	if !strings.Contains(v, "more fields") {
		t.Errorf("want the overflow line:\n%s", v)
	}
	if rows := strings.Count(v, "example.com\n"); rows < listMinRows {
		t.Errorf("list shrank below its preference:\n%s", v)
	}
}

func TestViewNeverCutsSourcesWithoutSayingHowMany(t *testing.T) {
	badges := []string{"CHEF", "GCP", "INVENTORY"}
	for width := 20; width <= 100; width++ {
		for height := 17; height <= 50; height++ { // below 17 the first strip has no spare line for the note
			out := strings.Join(viewLines(inventoryHost(), width, height), "\n")
			missing := 0
			for _, b := range badges {
				if !strings.Contains(out, " "+b) {
					missing++
				}
			}
			if want := fmt.Sprintf("+%d more sources", missing); missing > 0 && !strings.Contains(out, want) {
				t.Fatalf("w=%d h=%d: %d sources missing but no %q:\n%s", width, height, missing, want, out)
			}
		}
	}
}
