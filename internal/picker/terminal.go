package picker

import (
	"io"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// Run drives m on the terminal: it reads keys from in (a TTY), draws to out
// (a TTY) and returns when the user chooses a Host or cancels. It is a thin
// bubbletea shell around Model; it is not covered by tests (no pty tests).
func Run(m Model, in *os.File, out io.Writer) (Action, error) {
	m.CaretOn = true
	final, err := tea.NewProgram(&program{m: m, w: 80, h: 24},
		tea.WithInput(in), tea.WithOutput(out), tea.WithAltScreen()).Run()
	if err != nil {
		return Action{Kind: ActionCancel}, err
	}
	return final.(*program).act, nil
}

// keyFromMsg maps a bubbletea key press to the picker's Key. Keys the picker
// does not use report false.
func keyFromMsg(k tea.KeyMsg) (Key, bool) {
	switch k.Type {
	case tea.KeyRunes, tea.KeySpace:
		if k.Alt && len(k.Runes) == 1 {
			switch k.Runes[0] {
			case 'b':
				return Key{Kind: KeyWordLeft}, true
			case 'f':
				return Key{Kind: KeyWordRight}, true
			}
		}
		if k.Alt || len(k.Runes) == 0 {
			return Key{}, false
		}
		return Key{Kind: KeyRune, Rune: k.Runes[0]}, true
	case tea.KeyBackspace:
		return Key{Kind: KeyBackspace}, true
	case tea.KeyLeft, tea.KeyCtrlB:
		if k.Alt {
			return Key{Kind: KeyWordLeft}, true
		}
		return Key{Kind: KeyLeft}, true
	case tea.KeyRight, tea.KeyCtrlF:
		if k.Alt {
			return Key{Kind: KeyWordRight}, true
		}
		return Key{Kind: KeyRight}, true
	case tea.KeyCtrlLeft:
		return Key{Kind: KeyWordLeft}, true
	case tea.KeyCtrlRight:
		return Key{Kind: KeyWordRight}, true
	case tea.KeyCtrlA, tea.KeyHome:
		return Key{Kind: KeyHome}, true
	case tea.KeyCtrlE, tea.KeyEnd:
		return Key{Kind: KeyEnd}, true
	case tea.KeyDelete, tea.KeyCtrlD:
		return Key{Kind: KeyDelete}, true
	case tea.KeyCtrlW:
		return Key{Kind: KeyDeleteWord}, true
	case tea.KeyCtrlU:
		return Key{Kind: KeyDeleteToStart}, true
	case tea.KeyCtrlK:
		return Key{Kind: KeyDeleteToEnd}, true
	case tea.KeyTab:
		return Key{Kind: KeyTab}, true
	case tea.KeyShiftTab:
		return Key{Kind: KeyShiftTab}, true
	case tea.KeyEnter:
		return Key{Kind: KeyEnter}, true
	case tea.KeyUp, tea.KeyCtrlP:
		return Key{Kind: KeyUp}, true
	case tea.KeyDown, tea.KeyCtrlN:
		return Key{Kind: KeyDown}, true
	case tea.KeyPgUp:
		return Key{Kind: KeyPageUp}, true
	case tea.KeyPgDown:
		return Key{Kind: KeyPageDown}, true
	case tea.KeyF1:
		return Key{Kind: KeyHelp}, true
	case tea.KeyEsc:
		return Key{Kind: KeyEsc}, true
	case tea.KeyCtrlC:
		return Key{Kind: KeyCtrlC}, true
	}
	return Key{}, false
}

// keysFromMsg maps a bubbletea key message to the Keys the picker applies, in
// order. A paste arrives as one message of several runes and yields one Key
// per rune; a key the picker does not use yields none.
func keysFromMsg(msg tea.KeyMsg) []Key {
	keys := []Key{}
	if msg.Type == tea.KeyRunes && !msg.Alt {
		for _, r := range msg.Runes {
			keys = append(keys, Key{Kind: KeyRune, Rune: r})
		}
	} else if k, ok := keyFromMsg(msg); ok {
		keys = append(keys, k)
	}
	return keys
}

// program adapts Model to tea.Model.
type program struct {
	m    Model
	w, h int
	act  Action
}

// blinkMsg toggles the query's caret.
type blinkMsg struct{}

const blinkEvery = 530 * time.Millisecond

func blink() tea.Cmd { return tea.Tick(blinkEvery, func(time.Time) tea.Msg { return blinkMsg{} }) }

// shimmerMsg advances an Animated Highlight.
type shimmerMsg struct{}

const shimmerEvery = 80 * time.Millisecond

func shimmer() tea.Cmd {
	return tea.Tick(shimmerEvery, func(time.Time) tea.Msg { return shimmerMsg{} })
}

func (p *program) Init() tea.Cmd {
	if Animated(p.m.Options.Highlight) {
		return tea.Batch(blink(), shimmer())
	}
	return blink()
}

func (p *program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case blinkMsg:
		p.m.CaretOn = !p.m.CaretOn
		return p, blink()
	case shimmerMsg:
		p.m.Phase++
		return p, shimmer()
	case tea.WindowSizeMsg:
		p.w, p.h = msg.Width, msg.Height
	case tea.KeyMsg:
		p.m.CaretOn = true // a key press shows the caret
		for _, k := range keysFromMsg(msg) {
			if k.Kind == KeyPageUp || k.Kind == KeyPageDown {
				k.Page = p.m.HostListRows(p.w, p.h)
			}
			var act Action
			p.m, act = p.m.Update(k)
			if act.Kind != ActionNone {
				p.act = act
				return p, tea.Quit
			}
		}
	}
	return p, nil
}

func (p *program) View() string { return strings.TrimRight(p.m.View(p.w, p.h), "\n") }
