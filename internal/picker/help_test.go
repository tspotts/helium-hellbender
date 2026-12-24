package picker

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func screen(m Model, w, h int) string { return ansi.Strip(m.View(w, h)) }

func TestQuestionMarkOnAnEmptyQueryOpensTheHelpBox(t *testing.T) {
	m := typeString(New(engine, ""), "?")
	if !m.HelpOpen || m.Query != "" {
		t.Fatalf("HelpOpen=%v Query=%q", m.HelpOpen, m.Query)
	}
	got := screen(m, 100, 36) // tall enough for the whole box, F4's line included
	for _, want := range []string{"Keyboard shortcuts", "ctrl-w", "delete the Filter term", "shift-tab", "esc: close"} {
		if !strings.Contains(got, want) {
			t.Fatalf("help box lacks %q:\n%s", want, got)
		}
	}
}

func TestQuestionMarkInsideAQueryIsTyped(t *testing.T) {
	m := typeString(New(engine, ""), "web?")
	if m.HelpOpen || m.Query != "web?" {
		t.Fatalf("HelpOpen=%v Query=%q", m.HelpOpen, m.Query)
	}
}

func TestF1OpensTheHelpBoxWhateverTheQuery(t *testing.T) {
	m := press(typeString(New(engine, ""), "web"), KeyHelp)
	if !m.HelpOpen || m.Query != "web" {
		t.Fatalf("HelpOpen=%v Query=%q", m.HelpOpen, m.Query)
	}
}

func TestHelpBoxTakesTheKeysAndEscClosesItWithoutCancelling(t *testing.T) {
	m := press(New(engine, "web"), KeyHelp)
	m = typeString(m, "xyz")
	m = press(m, KeyBackspace, KeyDeleteToStart, KeyDown)
	if m.Query != "web" || m.Cursor != 0 {
		t.Fatalf("keys leaked through the Help box: Query=%q Cursor=%d", m.Query, m.Cursor)
	}
	m, act := m.Update(Key{Kind: KeyEnter})
	if act.Kind != ActionNone {
		t.Fatalf("Enter under the Help box acted: %+v", act)
	}
	m, act = m.Update(Key{Kind: KeyEsc})
	if m.HelpOpen || act.Kind != ActionNone || m.Query != "web" {
		t.Fatalf("Esc: HelpOpen=%v act=%+v Query=%q", m.HelpOpen, act, m.Query)
	}
	if _, act = m.Update(Key{Kind: KeyEsc}); act.Kind != ActionCancel {
		t.Fatalf("second Esc did not cancel: %+v", act)
	}
}

func TestQuestionMarkAndQCloseTheHelpBox(t *testing.T) {
	for _, r := range "?q" {
		m := press(New(engine, ""), KeyHelp)
		m, _ = m.Update(Key{Kind: KeyRune, Rune: r})
		if m.HelpOpen {
			t.Fatalf("%q did not close the Help box", r)
		}
	}
}

func TestHelpBoxFitsAndStaysOverThePicker(t *testing.T) {
	m := press(New(engine, ""), KeyHelp)
	for _, sz := range [][2]int{{120, 24}, {80, 24}, {60, 12}} {
		out := screen(m, sz[0], sz[1])
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) > sz[1] {
			t.Fatalf("%dx%d: %d lines", sz[0], sz[1], len(lines))
		}
		for _, l := range lines {
			if w := ansi.StringWidth(l); w > sz[0] {
				t.Fatalf("%dx%d: line of %d cells: %q", sz[0], sz[1], w, l)
			}
		}
	}
	// wide enough for two columns the whole box fits 24 lines
	out := screen(m, 120, 24)
	if !strings.Contains(out, "ctrl-k") || !strings.Contains(out, "pgdn") {
		t.Fatalf("two-column box lost bindings at 120x24:\n%s", out)
	}
	// the Picker shows around the box
	if first := strings.Split(out, "\n")[0]; !strings.Contains(first, "❯") {
		t.Fatalf("Query line not visible above the box:\n%s", out)
	}
}

func TestKeyHintsAdvertiseHelpOnlyWhereQuestionMarkWorks(t *testing.T) {
	m := New(engine, "")
	if !strings.Contains(screen(m, 80, 20), "?: help") {
		t.Fatalf("empty query: no help hint:\n%s", screen(m, 80, 20))
	}
	m = typeString(m, "w")
	if strings.Contains(screen(m, 80, 20), "?: help") {
		t.Fatalf("?: help hinted though ? would be typed")
	}
	if !strings.Contains(screen(m, 80, 20), "F1: help") {
		t.Fatalf("no F1 hint over a non-empty query")
	}
}

func TestF1IsTheHelpKey(t *testing.T) {
	got := keysFromMsg(tea.KeyPressMsg{Code: tea.KeyF1})
	if len(got) != 1 || got[0].Kind != KeyHelp {
		t.Fatalf("got %+v", got)
	}
}

// F3 and F4 do nothing while the Query is empty, so the Key hints name them
// only once there is a Query, and not while the Completion box is open.
func TestKeyHintsListF3AndF4OnlyOverANonEmptyQuery(t *testing.T) {
	m := New(engine, "")
	if out := screen(m, 100, 20); strings.Contains(out, "F3") || strings.Contains(out, "F4") {
		t.Fatalf("F3 or F4 hinted over an empty Query:\n%s", out)
	}
	m = typeString(m, "w")
	out := screen(m, 100, 20)
	if !strings.Contains(out, "F3: search") || !strings.Contains(out, "F4: exec") {
		t.Fatalf("Key hints lack F3: search and F4: exec over a non-empty Query:\n%s", out)
	}
}

// The keys do nothing over a Query that is only blanks (they check it trimmed),
// so the hints do not name them there either.
func TestKeyHintsDoNotListF3AndF4OverABlankQuery(t *testing.T) {
	m := typeString(New(engine, ""), "  ")
	if out := screen(m, 100, 20); strings.Contains(out, "F3") || strings.Contains(out, "F4") {
		t.Fatalf("F3 or F4 hinted over a Query of blanks:\n%s", out)
	}
}
