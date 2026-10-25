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

func tviewLayoutModel(layout settings.Layout) Model {
	m := tviewModel("")
	m.Options.Layout = layout
	return m
}

// locate is the row and column (in cells) of the first line holding want.
func (s *tviewSession) locate(want string) (row, col int, ok bool) {
	for y, l := range s.lines() {
		if i := strings.Index(l, want); i >= 0 {
			return y, len([]rune(l[:i])), true
		}
	}
	return 0, 0, false
}

// resize is a window resize: the screen takes the new size, then tview is told.
func (s *tviewSession) resize(w, h int) {
	s.sim.drawing.Lock()
	s.sim.SetSize(w, h)
	s.sim.drawing.Unlock()
	s.sim.PostEvent(tcell.NewEventResize(w, h))
}

func TestTviewStackedPutsTheHostDetailBelowTheHostList(t *testing.T) {
	s := startTview(t, tviewLayoutModel(settings.LayoutStacked), 80, 24)
	listRow, _, ok1 := s.locate("db-01.example.com")
	tileRow, _, ok2 := s.locate("gcp-prod · proj-db")
	if !ok1 || !ok2 {
		t.Fatalf("Host list or tile missing:\n%s", s.screen())
	}
	if tileRow <= listRow {
		t.Errorf("tile at row %d, list at row %d; want the tile below the list:\n%s", tileRow, listRow, s.screen())
	}
	checkGolden(t, "tview-layout-stacked.txt", goldenChrome(s, "stacked Layout", 80, 24))
}

func TestTviewSideBySideGivesTheHostListTheFullHeightAndTheDetailThePaneToItsRight(t *testing.T) {
	s := startTview(t, tviewLayoutModel(settings.LayoutSideBySide), 120, 30)
	listRow, listCol, ok1 := s.locate("db-01.example.com")
	tileRow, tileCol, ok2 := s.locate("gcp-prod · proj-db")
	if !ok1 || !ok2 {
		t.Fatalf("Host list or tile missing:\n%s", s.screen())
	}
	if tileCol <= listCol || tileRow > listRow {
		t.Errorf("tile at row %d col %d, list at row %d col %d; want the tile right of the list:\n%s", tileRow, tileCol, listRow, listCol, s.screen())
	}
	lines := s.lines()
	if !strings.HasPrefix(lines[28], "└") {
		t.Errorf("Host list does not run to the Key hints; row 28 = %q\n%s", lines[28], s.screen())
	}
	checkGolden(t, "tview-layout-side-by-side.txt", goldenChrome(s, "side-by-side Layout", 120, 30))
}

func TestTviewAutoSwitchesAtTheThresholdAndFallsBackToStackedWhenTheWindowNarrows(t *testing.T) {
	sideBySide := func(s *tviewSession) bool {
		listRow, _, _ := s.locate("db-01.example.com")
		tileRow, _, _ := s.locate("gcp-prod · proj-db")
		return tileRow <= listRow
	}
	s := startTview(t, tviewLayoutModel(settings.LayoutAuto), 100, 24)
	if !sideBySide(s) {
		t.Errorf("100 columns must be side by side:\n%s", s.screen())
	}
	s.resize(99, 24)
	s.waitFor("auto to fall back to stacked", func(string) bool { return !sideBySide(s) })
	s.resize(100, 24)
	s.waitFor("auto to return to side by side", func(string) bool { return sideBySide(s) })
}

func TestTviewNarrowAndShortTerminalsDoNotGarbleTheFrame(t *testing.T) {
	for _, layout := range []settings.Layout{settings.LayoutStacked, settings.LayoutSideBySide, settings.LayoutAuto} {
		for _, size := range [][2]int{{20, 10}, {40, 5}, {12, 3}, {100, 4}, {4, 4}, {1, 1}} {
			t.Run(fmt.Sprintf("layout%d/%dx%d", layout, size[0], size[1]), func(t *testing.T) {
				s := startTviewAnySize(t, tviewLayoutModel(layout), size[0], size[1])
				s.key(tcell.KeyDown, 0)
				s.typeText("w")
				s.waitFor("the Query", func(screen string) bool { return size[0] < 4 || strings.Contains(screen, "w") })
				for y, l := range s.lines() {
					if n := len([]rune(l)); n > size[0] {
						t.Errorf("row %d is %d cells in a %d wide screen: %q", y, n, size[0], l)
					}
				}
				if size[0] >= 12 && !strings.Contains(s.screen(), "❯") {
					t.Errorf("the Query line is gone:\n%s", s.screen())
				}
			})
		}
	}
}

func TestTviewWideAndMultibyteCharactersKeepBordersAligned(t *testing.T) {
	hosts := []model.Host{
		{Name: "日本語-01.example.com", Sources: []model.Provenance{{Source: "gcp-prod", SourceType: "gcp", Scope: "プロジェクト",
			Attributes: map[string]model.Values{"zone": {"東京-1"}, "owner": {"café ☕ ünï"}}}}},
		{Name: "web-02.example.com", Sources: []model.Provenance{{Source: "chef", SourceType: "chef", Scope: "prod"}}},
	}
	for _, layout := range []settings.Layout{settings.LayoutStacked, settings.LayoutSideBySide} {
		m := New(func(q string) []model.Host { return search.Run(hosts, search.Parse(q)) }, "")
		m.Options.Layout = layout
		s := startTview(t, m, 100, 24) // wide enough that the tile cap leaves room for the whole Tile title
		s.key(tcell.KeyDown, 0)
		s.waitFor("the Selection to move", func(screen string) bool { return strings.Contains(screen, "プ ロ ジ ェ ク ト") })
		// A miscounted wide character shows as a Host list box whose right edge
		// wanders: every row between its corners has the border in one column.
		cs, w, h := s.sim.snapshot()
		edge := -1
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if c := cs[y*w+x]; len(c.Runes) > 0 && c.Runes[0] == '┐' && edge < 0 {
					edge = x
				}
			}
			if edge >= 0 {
				if c := cs[y*w+edge]; len(c.Runes) == 0 || !strings.ContainsRune("┐│┘", c.Runes[0]) {
					t.Errorf("layout %d: row %d lacks a border at col %d:\n%s", layout, y, edge, s.screen())
				}
				if c := cs[y*w+edge]; len(c.Runes) > 0 && c.Runes[0] == '┘' {
					break
				}
			}
		}
		if !strings.Contains(s.screen(), "日 本 語 -01.example.com") {
			t.Errorf("layout %d: multibyte text missing:\n%s", layout, s.screen())
		}
		checkGolden(t, fmt.Sprintf("tview-layout-multibyte-%d.txt", layout), goldenChrome(s, "multibyte frame", 100, 24))
	}
}
