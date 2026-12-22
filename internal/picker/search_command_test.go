package picker

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// F3 and ctrl-o both leave the Picker with the Query as typed, whatever the
// Selection is.
func TestSearchCommandKeyLeavesWithTheTypedQuery(t *testing.T) {
	m := press(New(engine, "web"), KeyDown)
	m, act := m.Update(Key{Kind: KeySearchCommand})
	if act.Kind != ActionSearchCommand || act.Query != "web" {
		t.Fatalf("act = %+v, want ActionSearchCommand with Query web", act)
	}
	if m.Query != "web" {
		t.Errorf("the Query changed to %q", m.Query)
	}
}

// An empty Query still gives a command: `hh search` lists every Host.
func TestSearchCommandKeyOnAnEmptyQuery(t *testing.T) {
	_, act := New(engine, "").Update(Key{Kind: KeySearchCommand})
	if act.Kind != ActionSearchCommand || act.Query != "" {
		t.Fatalf("act = %+v", act)
	}
}

// The Choice preview is only a peek: the typed Query is what leaves.
func TestSearchCommandKeyWithTheCompletionBoxOpenGivesTheTypedQuery(t *testing.T) {
	m := press(completing(regionHosts(3), "re"), KeyTab)
	if !m.complete.open {
		t.Fatal("the box should be open")
	}
	typed := m.Query
	m = press(m, KeyDown) // preview another Choice
	if m.complete.preview == typed {
		t.Fatalf("the preview %q should differ from the typed Query", m.complete.preview)
	}
	_, act := m.Update(Key{Kind: KeySearchCommand})
	if act.Kind != ActionSearchCommand || act.Query != typed {
		t.Fatalf("act = %+v, want the typed Query %q", act, typed)
	}
}

// The Help box and the Theme modal take every key they do not use.
func TestSearchCommandKeyDoesNothingUnderAModal(t *testing.T) {
	for name, m := range map[string]Model{
		"help":  press(New(engine, "web"), KeyHelp),
		"theme": press(New(engine, "web"), KeyTheme),
	} {
		if _, act := m.Update(Key{Kind: KeySearchCommand}); act.Kind != ActionNone {
			t.Errorf("%s: act = %+v, want none", name, act)
		}
	}
}

func TestF3AndCtrlODecodeToTheSearchCommandKey(t *testing.T) {
	for name, msg := range map[string]tea.KeyPressMsg{
		"F3":     {Code: tea.KeyF3},
		"ctrl-o": {Code: 'o', Mod: tea.ModCtrl},
	} {
		got := keysFromMsg(msg)
		if len(got) != 1 || got[0].Kind != KeySearchCommand {
			t.Errorf("%s decoded to %+v", name, got)
		}
	}
}

func TestHelpBoxListsTheSearchCommandKey(t *testing.T) {
	got := screen(press(New(engine, ""), KeyHelp), 100, 32)
	for _, want := range []string{"F3, ctrl-o", "print the search command"} {
		if !strings.Contains(got, want) {
			t.Errorf("help box lacks %q:\n%s", want, got)
		}
	}
}
