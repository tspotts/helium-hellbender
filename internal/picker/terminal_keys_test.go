package picker

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestKeysFromMsg(t *testing.T) {
	r := func(c rune) Key { return Key{Kind: KeyRune, Rune: c} }
	for _, c := range []struct {
		name string
		msg  tea.KeyPressMsg
		want []Key
	}{
		{"plain rune", tea.KeyPressMsg{Text: "a"}, []Key{r('a')}},
		{"multi-byte rune", tea.KeyPressMsg{Text: "é"}, []Key{r('é')}},
		{"text of several runes is one Key per rune", tea.KeyPressMsg{Text: "日本"}, []Key{r('日'), r('本')}},
		{"alt-b is a word move", tea.KeyPressMsg{Code: 'b', Mod: tea.ModAlt}, []Key{{Kind: KeyWordLeft}}},
		{"alt-f is a word move", tea.KeyPressMsg{Code: 'f', Mod: tea.ModAlt}, []Key{{Kind: KeyWordRight}}},
		{"other alt rune is dropped", tea.KeyPressMsg{Code: 'x', Mod: tea.ModAlt}, []Key{}},
		{"alt with several runes is dropped", tea.KeyPressMsg{Text: "bf", Mod: tea.ModAlt}, []Key{}},
		{"empty runes", tea.KeyPressMsg{}, []Key{}},
		{"space", tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}, []Key{r(' ')}},
		{"backspace", tea.KeyPressMsg{Code: tea.KeyBackspace}, []Key{{Kind: KeyBackspace}}},
		{"enter", tea.KeyPressMsg{Code: tea.KeyEnter}, []Key{{Kind: KeyEnter}}},
		{"ctrl-t opens the Theme modal", tea.KeyPressMsg{Code: 't', Mod: tea.ModCtrl}, []Key{{Kind: KeyTheme}}},
		{"F2 opens the Theme modal", tea.KeyPressMsg{Code: tea.KeyF2}, []Key{{Kind: KeyTheme}}},
		{"ctrl-w", tea.KeyPressMsg{Code: 'w', Mod: tea.ModCtrl}, []Key{{Kind: KeyDeleteWord}}},
		{"ctrl-u", tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}, []Key{{Kind: KeyDeleteToStart}}},
		{"ctrl-k", tea.KeyPressMsg{Code: 'k', Mod: tea.ModCtrl}, []Key{{Kind: KeyDeleteToEnd}}},
		{"alt-left", tea.KeyPressMsg{Code: tea.KeyLeft, Mod: tea.ModAlt}, []Key{{Kind: KeyWordLeft}}},
		{"ctrl-right", tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModCtrl}, []Key{{Kind: KeyWordRight}}},
		{"up", tea.KeyPressMsg{Code: tea.KeyUp}, []Key{{Kind: KeyUp}}},
		{"ctrl-n", tea.KeyPressMsg{Code: 'n', Mod: tea.ModCtrl}, []Key{{Kind: KeyDown}}},
		{"esc", tea.KeyPressMsg{Code: tea.KeyEscape}, []Key{{Kind: KeyEsc}}},
		{"ctrl-c", tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, []Key{{Kind: KeyCtrlC}}},
		{"tab", tea.KeyPressMsg{Code: tea.KeyTab}, []Key{{Kind: KeyTab}}},
		{"shift-tab", tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}, []Key{{Kind: KeyShiftTab}}},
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

// bubbletea v2 delivers a paste as a PasteMsg, not a key press.
func TestRuneKeysIsOneKeyPerRuneOfAPaste(t *testing.T) {
	r := func(c rune) Key { return Key{Kind: KeyRune, Rune: c} }
	for _, c := range []struct {
		name, paste string
		want        []Key
	}{
		{"words", "web 1", []Key{r('w'), r('e'), r('b'), r(' '), r('1')}},
		{"newline and tab are kept for the Model to turn into spaces", "a\nb\tc",
			[]Key{r('a'), r('\n'), r('b'), r('\t'), r('c')}},
		{"CJK", "日本", []Key{r('日'), r('本')}},
		{"empty", "", []Key{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := runeKeys(c.paste)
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
	p.Update(tea.PasteMsg{Content: "x\ny\tz"})
	if p.m.Query != "ax y zb" || p.m.Caret != 6 {
		t.Errorf("query %q caret %d", p.m.Query, p.m.Caret)
	}
}
