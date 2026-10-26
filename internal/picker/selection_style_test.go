package picker

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// selectionHosts are three Hosts with an address each, so row 1 is the middle.
func selectionHosts() []model.Host {
	var hs []model.Host
	for i := 1; i <= 3; i++ {
		h := named(fmt.Sprintf("host-%d", i))
		h.Addresses = []model.Address{{Kind: model.KindInternal, Value: fmt.Sprintf("10.0.0.%d", i)}}
		hs = append(hs, h)
	}
	return hs
}

// selectionModel is the Picker over selectionHosts with row 1 selected.
func selectionModel(s settings.SelectionStyle, l settings.Layout) Model {
	m := New(fixedHosts(selectionHosts()...), "")
	m.Options.Layout = l
	m.Options.SelectionStyle = s
	m.Cursor = 1
	return m
}

// rowLine is the View line (plain and raw) of the Host list row for name.
func rowLine(t *testing.T, view, name string) (plainLine, raw string) {
	t.Helper()
	for _, l := range strings.Split(view, "\n") {
		if p := strip(l); strings.Contains(p, name) {
			return p, l
		}
	}
	t.Fatalf("no row for %s in\n%s", name, strip(view))
	return "", ""
}

const (
	barBackground  = "48;2;199;146;234"
	tintBackground = "48;2;58;42;82"
)

func TestSelectionStyleMarkerIsTheDefaultAndDrawsTheBarMarker(t *testing.T) {
	m := selectionModel(settings.SelectionStyleMarker, settings.LayoutStacked)
	if (settings.PickerOptions{}).SelectionStyle != settings.SelectionStyleMarker {
		t.Fatal("the zero PickerOptions is not marker")
	}
	view := m.View(60, 20)
	if p, _ := rowLine(t, view, "host-2"); p != "▌ host-2" {
		t.Errorf("selected row = %q", p)
	}
	if p, _ := rowLine(t, view, "host-1"); p != "  host-1" {
		t.Errorf("other row = %q", p)
	}
}

func TestSelectionStyleBarFillsTheSelectedRowWithTheAccent(t *testing.T) {
	view := selectionModel(settings.SelectionStyleBar, settings.LayoutStacked).View(60, 20)
	p, raw := rowLine(t, view, "host-2")
	if !strings.HasPrefix(p, "▶ host-2") || ansi.StringWidth(p) != 60 {
		t.Errorf("selected row = %q (%d cells), want a ▶ row 60 cells wide", p, ansi.StringWidth(p))
	}
	if !strings.Contains(raw, barBackground) {
		t.Errorf("selected row has no accent background: %q", raw)
	}
	if p, raw := rowLine(t, view, "host-1"); p != "  host-1" || strings.Contains(raw, barBackground) {
		t.Errorf("other row = %q", raw)
	}
}

func TestSelectionStyleFocusDimsEveryRowButTheSelected(t *testing.T) {
	view := selectionModel(settings.SelectionStyleFocus, settings.LayoutStacked).View(60, 20)
	if p, _ := rowLine(t, view, "host-2"); p != "❯ host-2" {
		t.Errorf("selected row = %q", p)
	}
	for _, name := range []string{"host-1", "host-3"} {
		p, raw := rowLine(t, view, name)
		if p != "  "+name || !strings.Contains(raw, "\x1b[2m") {
			t.Errorf("%s row = %q, want faint", name, raw)
		}
	}
	if _, raw := rowLine(t, view, "host-2"); strings.Contains(raw, "\x1b[2m") {
		t.Errorf("selected row is faint: %q", raw)
	}
}

func TestSelectionStyleTintTintsTheRowAndSpellsOutEnter(t *testing.T) {
	view := selectionModel(settings.SelectionStyleTint, settings.LayoutStacked).View(60, 20)
	p, raw := rowLine(t, view, "host-2")
	if !strings.HasPrefix(p, "▶ host-2") || !strings.HasSuffix(p, " ⏎ connect") || ansi.StringWidth(p) != 60 {
		t.Errorf("selected row = %q (%d cells)", p, ansi.StringWidth(p))
	}
	if !strings.Contains(raw, tintBackground) {
		t.Errorf("selected row is not tinted: %q", raw)
	}
	if p, raw := rowLine(t, view, "host-1"); p != "  host-1" || strings.Contains(raw, tintBackground) {
		t.Errorf("other row = %q", raw)
	}
}

func TestSelectionStyleTintKeepsTheRowWhenTheHintDoesNotFit(t *testing.T) {
	m := New(fixedHosts(named("a-rather-long-host-name.example.com")), "")
	m.Options.SelectionStyle = settings.SelectionStyleTint
	p, _ := rowLine(t, m.View(30, 20), "a-rather")
	if strings.Contains(p, "connect") || ansi.StringWidth(p) > 30 {
		t.Errorf("selected row = %q", p)
	}
}

func TestSelectionStyleArrowsPointBothWaysAndTheFooterNamesTheHost(t *testing.T) {
	view := selectionModel(settings.SelectionStyleArrows, settings.LayoutStacked).View(60, 20)
	p, raw := rowLine(t, view, "host-2")
	if !strings.HasPrefix(p, "▶ host-2") || !strings.HasSuffix(strings.TrimRight(p, " "), "◀") || ansi.StringWidth(p) != 60 {
		t.Errorf("selected row = %q (%d cells)", p, ansi.StringWidth(p))
	}
	if !strings.Contains(raw, tintBackground) {
		t.Errorf("selected row is not tinted: %q", raw)
	}
	if !strings.Contains(strip(view), "enter: connect to host-2  esc: cancel") {
		t.Errorf("footer does not name the Host:\n%s", strip(view))
	}
}

func TestSelectionStyleArrowsNameTheHostWhileCompletionIsOffered(t *testing.T) {
	m := completing(regionHosts(8), "region:")
	m.Options.SelectionStyle = settings.SelectionStyleArrows
	h, ok := m.Selected()
	if !ok {
		t.Fatal("no Selection")
	}
	if v := strip(m.View(100, 24)); !strings.Contains(v, "enter: connect to "+h.Name+"  esc: cancel  tab: complete") {
		t.Errorf("footer does not name the Host:\n%s", v)
	}
}

var sgrSeq = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestFilledSelectionRowsKeepTheirBackgroundUnderEveryHighlight(t *testing.T) {
	for _, s := range []settings.SelectionStyle{settings.SelectionStyleBar, settings.SelectionStyleTint, settings.SelectionStyleArrows} {
		bg := "\x1b[" + tintSGR + "m"
		if s == settings.SelectionStyleBar {
			bg = "\x1b[" + barSGR + "m"
		}
		for highlight := settings.HighlightUnderline; highlight <= settings.HighlightSpinline; highlight++ {
			for _, phase := range []int{0, 1, 7, 23} {
				m := selectionModel(s, settings.LayoutStacked)
				m.Query, m.Options.Highlight, m.Phase = "host", highlight, phase
				m.refresh()
				_, raw := rowLine(t, m.View(60, 20), "▶ ")
				seqs := sgrSeq.FindAllString(raw, -1)
				for i, seq := range seqs {
					reset := seq == "\x1b[m" || seq == "\x1b[0m" || seq == "\x1b[49m"
					if reset && i+1 < len(seqs) && seqs[i+1] != bg {
						t.Errorf("%v under highlight %v phase %d: %q is not followed by the row's background in %q", s, highlight, phase, seq, raw)
						break
					}
				}
			}
		}
	}
}

func TestOtherSelectionStylesLeaveTheFooterAlone(t *testing.T) {
	for _, s := range []settings.SelectionStyle{settings.SelectionStyleMarker, settings.SelectionStyleBar, settings.SelectionStyleFocus, settings.SelectionStyleTint} {
		if v := strip(selectionModel(s, settings.LayoutStacked).View(60, 20)); !strings.Contains(v, "enter: connect  esc: cancel") {
			t.Errorf("%v: footer changed:\n%s", s, v)
		}
	}
}

func TestEverySelectionStyleStaysInsideTheTerminalInBothLayouts(t *testing.T) {
	for _, name := range settings.SelectionStyleNames() {
		s, _ := settings.ParseSelectionStyle(name)
		for _, l := range []settings.Layout{settings.LayoutStacked, settings.LayoutSideBySide} {
			for _, width := range []int{20, 40, 80, 120} {
				view := selectionModel(s, l).View(width, 12)
				for _, line := range strings.Split(strip(view), "\n") {
					if w := ansi.StringWidth(line); w > width {
						t.Errorf("%s %v w=%d: line is %d cells: %q", name, l, width, w, line)
					}
				}
				if _, raw := rowLine(t, view, "host-2"); s != settings.SelectionStyleMarker && !strings.Contains(raw, "\x1b[") {
					t.Errorf("%s %v w=%d: selected row is unstyled", name, l, width)
				}
			}
		}
	}
}
