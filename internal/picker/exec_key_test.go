package picker

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestF4LeavesTheQueryForHhExec(t *testing.T) {
	m := typeString(New(engine, ""), "web !db")
	_, act := m.Update(Key{Kind: KeyExec})
	if act.Kind != ActionExec || act.Query != "web !db" {
		t.Fatalf("got %+v, want ActionExec with the Query", act)
	}
}

func TestF4DoesNothingOnAnEmptyQuery(t *testing.T) {
	for _, q := range []string{"", "   "} {
		m, act := New(engine, q).Update(Key{Kind: KeyExec})
		if act.Kind != ActionNone || m.Query != q {
			t.Fatalf("Query %q: got %+v, Query %q", q, act, m.Query)
		}
	}
}

func TestF4DoesNothingWhileTheHelpBoxIsOpen(t *testing.T) {
	m := press(New(engine, "web"), KeyHelp)
	m, act := m.Update(Key{Kind: KeyExec})
	if act.Kind != ActionNone || !m.HelpOpen || m.Query != "web" {
		t.Fatalf("got %+v, HelpOpen=%v, Query %q", act, m.HelpOpen, m.Query)
	}
}

func TestF4DoesNothingWhileTheThemeModalIsOpen(t *testing.T) {
	m := press(New(engine, "web"), KeyTheme)
	m, act := m.Update(Key{Kind: KeyExec})
	if act.Kind != ActionNone || !m.ThemeOpen() || m.Query != "web" {
		t.Fatalf("got %+v, ThemeOpen=%v, Query %q", act, m.ThemeOpen(), m.Query)
	}
}

// F3 and F4 each hand over the same Query, to a different command.
func TestF3StillLeavesTheQueryForHhSearchBesideF4(t *testing.T) {
	m := typeString(New(engine, ""), "web !db")
	if _, act := m.Update(Key{Kind: KeySearch}); act.Kind != ActionSearch || act.Query != "web !db" {
		t.Fatalf("F3: got %+v, want ActionSearch with the Query", act)
	}
	if _, act := m.Update(Key{Kind: KeyExec}); act.Kind != ActionExec || act.Query != "web !db" {
		t.Fatalf("F4: got %+v, want ActionExec with the Query", act)
	}
}

func TestF4IsDecodedFromTheTerminal(t *testing.T) {
	got := keysFromMsg(tea.KeyPressMsg{Code: tea.KeyF4})
	if len(got) != 1 || got[0].Kind != KeyExec {
		t.Fatalf("got %+v", got)
	}
}

func TestHelpBoxListsF4(t *testing.T) {
	got := screen(press(New(engine, ""), KeyHelp), 100, 32)
	for _, want := range []string{"F4", "leave with an hh exec line"} {
		if !strings.Contains(got, want) {
			t.Fatalf("help box lacks %q:\n%s", want, got)
		}
	}
}
