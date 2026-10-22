package picker

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestKeysFromMsg(t *testing.T) {
	r := func(c rune) Key { return Key{Kind: KeyRune, Rune: c} }
	for _, c := range []struct {
		name string
		msg  tea.KeyMsg
		want []Key
	}{
		{"plain rune", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")}, []Key{r('a')}},
		{"multi-byte rune", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("é")}, []Key{r('é')}},
		{"paste is one Key per rune", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("web 1"), Paste: true},
			[]Key{r('w'), r('e'), r('b'), r(' '), r('1')}},
		{"paste keeps newline and tab for the Model to turn into spaces",
			tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a\nb\tc"), Paste: true},
			[]Key{r('a'), r('\n'), r('b'), r('\t'), r('c')}},
		{"paste of CJK", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("日本")}, []Key{r('日'), r('本')}},
		{"alt-b is a word move", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("b"), Alt: true}, []Key{{Kind: KeyWordLeft}}},
		{"alt-f is a word move", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f"), Alt: true}, []Key{{Kind: KeyWordRight}}},
		{"other alt rune is dropped", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x"), Alt: true}, []Key{}},
		{"alt with several runes is dropped", tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("bf"), Alt: true}, []Key{}},
		{"empty runes", tea.KeyMsg{Type: tea.KeyRunes}, []Key{}},
		{"space", tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}, []Key{r(' ')}},
		{"backspace", tea.KeyMsg{Type: tea.KeyBackspace}, []Key{{Kind: KeyBackspace}}},
		{"enter", tea.KeyMsg{Type: tea.KeyEnter}, []Key{{Kind: KeyEnter}}},
		{"ctrl-w", tea.KeyMsg{Type: tea.KeyCtrlW}, []Key{{Kind: KeyDeleteWord}}},
		{"ctrl-u", tea.KeyMsg{Type: tea.KeyCtrlU}, []Key{{Kind: KeyDeleteToStart}}},
		{"ctrl-k", tea.KeyMsg{Type: tea.KeyCtrlK}, []Key{{Kind: KeyDeleteToEnd}}},
		{"alt-left", tea.KeyMsg{Type: tea.KeyLeft, Alt: true}, []Key{{Kind: KeyWordLeft}}},
		{"ctrl-right", tea.KeyMsg{Type: tea.KeyCtrlRight}, []Key{{Kind: KeyWordRight}}},
		{"up", tea.KeyMsg{Type: tea.KeyUp}, []Key{{Kind: KeyUp}}},
		{"ctrl-n", tea.KeyMsg{Type: tea.KeyCtrlN}, []Key{{Kind: KeyDown}}},
		{"esc", tea.KeyMsg{Type: tea.KeyEsc}, []Key{{Kind: KeyEsc}}},
		{"ctrl-c", tea.KeyMsg{Type: tea.KeyCtrlC}, []Key{{Kind: KeyCtrlC}}},
		{"tab", tea.KeyMsg{Type: tea.KeyTab}, []Key{{Kind: KeyTab}}},
		{"shift-tab", tea.KeyMsg{Type: tea.KeyShiftTab}, []Key{{Kind: KeyShiftTab}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := keysFromMsg(c.msg)
			if len(got) != len(c.want) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("got %+v, want %+v", got, c.want)
				}
			}
		})
	}
}

// A pasted block goes through the driver's Update the way typed keys do.
func TestDriverPasteAppliesEachRuneAtTheCaret(t *testing.T) {
	p := &program{m: New(engine, "ab"), w: 80, h: 24}
	p.m.Caret = 1
	p.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x\ny\tz"), Paste: true})
	if p.m.Query != "ax y zb" || p.m.Caret != 6 {
		t.Errorf("query %q caret %d", p.m.Query, p.m.Caret)
	}
}
