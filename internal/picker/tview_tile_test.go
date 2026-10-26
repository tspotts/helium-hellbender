package picker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// hostModel is the Picker over the one Host h, with query typed.
func hostModel(h model.Host, query string) Model {
	m := New(func(q string) []model.Host { return search.Run([]model.Host{h}, search.Parse(q)) }, query)
	m.Options.Layout = settings.LayoutSideBySide // the Layout these tests were written against
	return m
}

// cellAt is the cell at column x, row y of the screen.
func (s *tviewSession) cellAt(x, y int) tcell.SimCell {
	cs, w, _ := s.sim.snapshot()
	return cs[y*w+x]
}

// find is the column and row of the first cell of text on the screen.
func (s *tviewSession) find(text string) (x, y int) {
	s.t.Helper()
	for y, line := range strings.Split(s.screen(), "\n") {
		if at := strings.Index(line, text); at >= 0 {
			return len([]rune(line[:at])), y
		}
	}
	s.t.Fatalf("%q is not on the screen:\n%s", text, s.screen())
	return 0, 0
}

func fgOf(c tcell.SimCell) tcell.Color {
	fg, _, _ := c.Style.Decompose()
	return fg
}

func gcpTileHost() model.Host {
	return model.Host{Name: "web-01.example.com", Sources: []model.Provenance{{
		Source: "gcp-prod", SourceType: "gcp", Scope: "proj-web", Name: "web-01",
		Addresses: []model.Address{
			{Kind: model.KindInternal, Value: "10.0.0.9"},
			{Kind: model.KindName, Value: "web-01"}, // repeats the Observation's name
		},
		Labels:     []string{"team=storage", "cluster=db"},
		Attributes: map[string]model.Values{"zone": {"us-central1-a"}, "os": {"debian-12"}},
	}}}
}

func chefTileHost() model.Host {
	return model.Host{Name: "app-01.example.com", Sources: []model.Provenance{{
		Source: "chef", SourceType: "chef", Scope: "chef.example.com",
		Attributes: map[string]model.Values{"policy_group": {"stable"}, "environment": {"prod"}, "last_run": {"4m ago"}},
	}}}
}

func inventoryTileHost() model.Host {
	return model.Host{Name: "rack-01.example.com", Sources: []model.Provenance{{
		Source: "inv", SourceType: "inventory", Scope: "dc1", Name: "rack-01.example.com",
		Addresses: []model.Address{
			{Kind: model.KindName, Value: "rack-01.example.com"},
			{Kind: model.KindInternal, Value: "10.2.0.1"},
		},
		Attributes: map[string]model.Values{"rack": {"r12"}, "ansible_user": {"deploy"}, "ansible_group": {"web", "edge"}},
	}}}
}

func staleTileHost() model.Host {
	h := gcpTileHost()
	h.Sources[0].Stale = true
	return h
}

func TestTviewGoldenSourceTiles(t *testing.T) {
	for _, c := range []struct {
		name string
		host model.Host
	}{
		{"gcp", gcpTileHost()},
		{"chef", chefTileHost()},
		{"inventory", inventoryTileHost()},
		{"relbase", relbaseHost()},
		{"stale", staleTileHost()},
		{"no-sources", model.Host{Name: "lonely.example.com"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := startTview(t, hostModel(c.host, ""), 100, 20)
			got := "# Golden frame of the tview Picker's Source tile, generated from our own screen, not a recording of an external tool.\n" +
				"# Rune grid, then the runs of cells with reverse or bold set. Regenerate: go test ./internal/picker -run Golden -update\n" +
				"== rune grid 100x20 ==\n" + s.screen() + "\n== reverse and bold runs ==\n" + s.styled()
			checkGolden(t, "tview-tile-"+c.name+".txt", got)
		})
	}
}

func TestTviewTileTitleIsTintedBySourceType(t *testing.T) {
	for _, c := range []struct {
		host model.Host
		typ  string
		text string
	}{
		{gcpTileHost(), "gcp", "gcp-prod · proj-web"},
		{chefTileHost(), "chef", "chef · chef.example.com"},
		{inventoryTileHost(), "inventory", "inv · dc1"},
		{relbaseHost(), "relbase", "relbase · relbase"},
	} {
		s := startTview(t, hostModel(c.host, ""), 100, 20)
		x, y := s.find(c.text)
		if got, want := fgOf(s.cellAt(x, y)), tcell.GetColor(sourceColor(c.typ)); got != want {
			t.Errorf("%s title colour = %v, want %v", c.typ, got, want)
		}
		if got, want := fgOf(s.cellAt(x-2, y)), tcell.GetColor(sourceColor(c.typ)); got != want {
			t.Errorf("%s border colour = %v, want %v", c.typ, got, want)
		}
	}
}

func TestTviewStaleTileHasGreyBorderAndStaleMark(t *testing.T) {
	s := startTview(t, hostModel(staleTileHost(), ""), 100, 20)
	x, y := s.find("gcp-prod · proj-web")
	if got := fgOf(s.cellAt(x-2, y)); got != staleGrey {
		t.Errorf("border colour = %v, want grey %v", got, staleGrey)
	}
	if !strings.Contains(strings.Split(s.screen(), "\n")[y], "proj-web STALE") {
		t.Errorf("no STALE mark in the Tile title:\n%s", s.screen())
	}
	fresh := startTview(t, hostModel(gcpTileHost(), ""), 100, 20)
	if strings.Contains(fresh.screen(), "STALE") {
		t.Errorf("a fresh tile is marked STALE:\n%s", fresh.screen())
	}
}

func TestTviewAHostSeenThroughSeveralScopesOfOneSourceHasATilePerScope(t *testing.T) {
	h := gcpTileHost()
	other := h.Sources[0]
	other.Scope = "proj-db"
	h.Sources = append(h.Sources, other)
	screen := startTview(t, hostModel(h, ""), 100, 30).screen()
	for _, want := range []string{"gcp-prod · proj-web", "gcp-prod · proj-db"} {
		if strings.Count(screen, want) != 1 {
			t.Errorf("want one tile titled %q:\n%s", want, screen)
		}
	}
}

func TestTviewANameAddressThatRepeatsTheObservationNameGetsNoTileRow(t *testing.T) {
	screen := startTview(t, hostModel(gcpTileHost(), ""), 100, 20).screen()
	if strings.Contains(screen, "name ") {
		t.Errorf("a name row is drawn:\n%s", screen)
	}
	if !strings.Contains(screen, "internal") {
		t.Errorf("the real address lost its row:\n%s", screen)
	}
}

func TestTviewTilesShowEveryAttributeLabelsAndAttributeGroupAsNestedBlocks(t *testing.T) {
	screen := startTview(t, hostModel(relbaseHost(), ""), 100, 20).screen()
	for _, want := range []string{"side", "database", "orders", "users", "-55", "master"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q:\n%s", want, screen)
		}
	}
	if strings.Count(screen, "╭") != 1 {
		t.Errorf("want one nested block:\n%s", screen)
	}
	gcp := startTview(t, hostModel(gcpTileHost(), ""), 100, 20).screen()
	if !strings.Contains(gcp, "labels") || !strings.Contains(gcp, "team") || !strings.Contains(gcp, "storage") {
		t.Errorf("the Labels group is missing:\n%s", gcp)
	}
}

func manyAttributes(n int) map[string]model.Values {
	attrs := map[string]model.Values{}
	for i := range n {
		attrs[fmt.Sprintf("attr_%02d", i)] = model.Values{fmt.Sprintf("value-%d", i)}
	}
	return attrs
}

func TestTviewOverflowLinesSayWhatWasCut(t *testing.T) {
	// A tile whose rows are cut ends in "+N more fields".
	h := model.Host{Name: "big.example.com", Sources: []model.Provenance{{
		Source: "chef", SourceType: "chef", Scope: "prod", Attributes: manyAttributes(30)}}}
	screen := startTview(t, hostModel(h, ""), 100, 12).screen()
	if !strings.Contains(screen, "more fields") || strings.Contains(screen, "attr_29") {
		t.Errorf("rows were not cut with an Overflow line:\n%s", screen)
	}

	// Tiles that do not fit give "+N more sources".
	var sources []model.Provenance
	for i := range 12 { // strips: three tiles across, so four strips of five lines
		sources = append(sources, model.Provenance{Source: "chef", SourceType: "chef", Scope: fmt.Sprintf("s%d", i),
			Attributes: manyAttributes(3)})
	}
	screen = startTview(t, hostModel(model.Host{Name: "multi.example.com", Sources: sources}, ""), 100, 16).screen()
	if !strings.Contains(screen, "more sources") || strings.Contains(screen, "chef · s11") {
		t.Errorf("tiles were not cut with an Overflow line:\n%s", screen)
	}

	// Nothing is cut, nothing is said.
	screen = startTview(t, hostModel(chefTileHost(), ""), 100, 20).screen()
	if strings.Contains(screen, "more") {
		t.Errorf("an Overflow line with nothing cut:\n%s", screen)
	}
}

func TestTviewAHostWithNoSourceShowsTheNoSourcesLine(t *testing.T) {
	screen := startTview(t, hostModel(model.Host{Name: "lonely.example.com"}, ""), 100, 20).screen()
	if !strings.Contains(screen, "no sources") {
		t.Errorf("no \"no sources\" line:\n%s", screen)
	}
}
