package picker

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestF3LeavesTheQueryForHhSearch(t *testing.T) {
	m := typeString(New(engine, ""), "web !db")
	_, act := m.Update(Key{Kind: KeySearch})
	if act.Kind != ActionSearch || act.Query != "web !db" {
		t.Fatalf("got %+v, want ActionSearch with the Query", act)
	}
}

func TestF3DoesNothingOnAnEmptyQuery(t *testing.T) {
	for _, q := range []string{"", "   "} {
		m, act := New(engine, q).Update(Key{Kind: KeySearch})
		if act.Kind != ActionNone || m.Query != q {
			t.Fatalf("Query %q: got %+v, Query %q", q, act, m.Query)
		}
	}
}

func TestF3IsDecodedFromTheTerminal(t *testing.T) {
	got := keysFromMsg(tea.KeyPressMsg{Code: tea.KeyF3})
	if len(got) != 1 || got[0].Kind != KeySearch {
		t.Fatalf("got %+v", got)
	}
}

func TestHelpBoxListsF3(t *testing.T) {
	if got := screen(press(New(engine, ""), KeyHelp), 100, 32); !strings.Contains(got, "F3") {
		t.Fatalf("help box lacks F3:\n%s", got)
	}
}
