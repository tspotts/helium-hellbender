package picker

import (
	"reflect"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// marked is the text of each run of cells drawn bold and underlined, the
// default Highlight, in reading order. The prompt is bold alone, so it is not
// one.
func (s *tviewSession) marked() []string {
	cs, w, h := s.sim.snapshot()
	var out []string
	for y := range h {
		var run strings.Builder
		flush := func() {
			if run.Len() > 0 {
				out = append(out, run.String())
				run.Reset()
			}
		}
		for x := range w {
			c := cs[y*w+x]
			_, _, attrs := c.Style.Decompose()
			if attrs&tcell.AttrBold != 0 && attrs&tcell.AttrUnderline != 0 && len(c.Runes) > 0 {
				run.WriteRune(c.Runes[0])
				continue
			}
			flush()
		}
		flush()
	}
	return out
}

// highlightHost has a name, an alias and three Attributes that a Query can hit
// in different ways: "improve" contains "pro" under a key that is not
// "environment", and "web-frontend" repeats the name's "web".
func highlightHost() model.Host {
	return model.Host{Name: "web-01.example.com", Aliases: []string{"box-17"}, Sources: []model.Provenance{{
		Source: "chef", SourceType: "chef", Scope: "prod",
		Attributes: map[string]model.Values{"environment": {"production"}, "note": {"improve"}, "role": {"web-frontend"}},
	}}}
}

func markedFor(t *testing.T, query string) []string {
	t.Helper()
	s := startTview(t, hostModel(highlightHost(), query), 100, 20)
	return s.marked()
}

func TestTviewFreeTermMarksItsMatchWhereverItIsDrawn(t *testing.T) {
	// The Host list row, then the role value in the tile; the key text "role" and
	// the Query line are not marked.
	if got, want := markedFor(t, "web"), []string{"web", "web"}; !reflect.DeepEqual(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
}

func TestTviewFilterTermMarksTheMatchedPartOfTheValueOnlyInItsField(t *testing.T) {
	// "improve" holds "pro" too, but under another key; the key "environment" is never marked.
	if got, want := markedFor(t, "environment:pro"), []string{"pro"}; !reflect.DeepEqual(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
	// A name filter marks the name in the Host list and nothing in the tile.
	if got, want := markedFor(t, "name:web"), []string{"web"}; !reflect.DeepEqual(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
}

func TestTviewFilterTermMarksNothingInAFieldThePickerDoesNotDraw(t *testing.T) {
	// The alias matches, so the Host is listed, but the Picker draws no alias.
	s := startTview(t, hostModel(highlightHost(), "name:box-17"), 100, 20)
	if !strings.Contains(s.screen(), "web-01.example.com") {
		t.Fatalf("the Host the alias matches is not listed:\n%s", s.screen())
	}
	if got := s.marked(); len(got) != 0 {
		t.Errorf("marked %q, want nothing", got)
	}
}

func TestTviewGoldenHighlights(t *testing.T) {
	for _, c := range []struct{ name, query string }{
		{"free", "web"},
		{"filter", "environment:pro"},
		{"free-and-filter", "web role:front"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := startTview(t, hostModel(highlightHost(), c.query), 100, 12)
			got := "# Golden frame of the tview Picker's Highlight, generated from our own screen, not a recording of an external tool.\n" +
				"# Rune grid, then the runs of cells with reverse, bold or underline set. Regenerate: go test ./internal/picker -run Golden -update\n" +
				"== query " + c.query + " ==\n" + s.screen() + "\n== reverse, bold and underline runs ==\n" + s.styled()
			checkGolden(t, "tview-highlight-"+c.name+".txt", got)
		})
	}
}
