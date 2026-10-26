package picker

import (
	"io"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// Run drives m on the terminal: it reads keys from in (a TTY), draws to out
// (a TTY) and returns when the user chooses a Host or cancels. It is a thin
// bubbletea shell around Model; it is not covered by tests (no pty tests).
func Run(m Model, in *os.File, out io.Writer) (Action, error) {
	m.CaretOn = true
	final, err := tea.NewProgram(&program{m: m, w: 80, h: 24},
		tea.WithInput(in), tea.WithOutput(out),
		tea.WithFPS(rendererFPS(m.Options.Highlight))).Run()
	if err != nil {
		return Action{Kind: ActionCancel}, err
	}
	return final.(*program).act, nil
}

// Renderer frame rates. bubbletea's renderer wakes on its own ticker at 60 Hz
// even when nothing changes, which was almost all of the Picker's idle CPU. A
// static style redraws only on a key press or a Caret blink, so it needs little
// more than keys to feel immediate; an Animated one redraws every shimmerEvery
// (12.5 Hz) and needs a rate above that, and one whose frame period divides it,
// so no Phase is dropped and each lands on whole frames: 25 is two per Phase.
const (
	staticFPS   = 10
	animatedFPS = 25
)

// rendererFPS is the renderer's maximum frame rate for a Highlight style.
func rendererFPS(s settings.Highlight) int {
	if Animated(s) {
		return animatedFPS
	}
	return staticFPS
}

// keyFromMsg maps a bubbletea key press to the picker's Key. Keys the picker
// does not use report false.
func keyFromMsg(k tea.KeyPressMsg) (Key, bool) {
	alt := k.Mod.Contains(tea.ModAlt)
	if k.Mod.Contains(tea.ModCtrl) {
		switch k.Code {
		case 'b':
			return Key{Kind: KeyLeft}, true
		case 'f':
			return Key{Kind: KeyRight}, true
		case tea.KeyLeft:
			return Key{Kind: KeyWordLeft}, true
		case tea.KeyRight:
			return Key{Kind: KeyWordRight}, true
		case 'a':
			return Key{Kind: KeyHome}, true
		case 'e':
			return Key{Kind: KeyEnd}, true
		case 'd':
			return Key{Kind: KeyDelete}, true
		case 'w':
			return Key{Kind: KeyDeleteWord}, true
		case 'u':
			return Key{Kind: KeyDeleteToStart}, true
		case 'k':
			return Key{Kind: KeyDeleteToEnd}, true
		case 'p':
			return Key{Kind: KeyUp}, true
		case 'n':
			return Key{Kind: KeyDown}, true
		case 'c':
			return Key{Kind: KeyCtrlC}, true
		}
		return Key{}, false
	}
	switch k.Code {
	case tea.KeyBackspace:
		return Key{Kind: KeyBackspace}, true
	case tea.KeyLeft:
		if alt {
			return Key{Kind: KeyWordLeft}, true
		}
		return Key{Kind: KeyLeft}, true
	case tea.KeyRight:
		if alt {
			return Key{Kind: KeyWordRight}, true
		}
		return Key{Kind: KeyRight}, true
	case tea.KeyHome:
		return Key{Kind: KeyHome}, true
	case tea.KeyEnd:
		return Key{Kind: KeyEnd}, true
	case tea.KeyDelete:
		return Key{Kind: KeyDelete}, true
	case tea.KeyTab:
		if k.Mod.Contains(tea.ModShift) {
			return Key{Kind: KeyShiftTab}, true
		}
		return Key{Kind: KeyTab}, true
	case tea.KeyEnter:
		return Key{Kind: KeyEnter}, true
	case tea.KeyUp:
		return Key{Kind: KeyUp}, true
	case tea.KeyDown:
		return Key{Kind: KeyDown}, true
	case tea.KeyPgUp:
		return Key{Kind: KeyPageUp}, true
	case tea.KeyPgDown:
		return Key{Kind: KeyPageDown}, true
	case tea.KeyF1:
		return Key{Kind: KeyHelp}, true
	case tea.KeyEscape:
		return Key{Kind: KeyEsc}, true
	}
	if alt {
		switch k.Code {
		case 'b':
			return Key{Kind: KeyWordLeft}, true
		case 'f':
			return Key{Kind: KeyWordRight}, true
		}
		return Key{}, false
	}
	if rs := []rune(k.Text); len(rs) > 0 {
		return Key{Kind: KeyRune, Rune: rs[0]}, true
	}
	return Key{}, false
}

// keysFromMsg maps a bubbletea key press to the Keys the picker applies, in
// order. Text that arrives as one press of several runes yields one Key per
// rune; a key the picker does not use yields none.
func keysFromMsg(msg tea.KeyPressMsg) []Key {
	if msg.Mod == 0 && msg.Text != "" {
		return runeKeys(msg.Text)
	}
	if k, ok := keyFromMsg(msg); ok {
		return []Key{k}
	}
	return []Key{}
}

// runeKeys is one Key per rune of s, for typed text or a paste.
func runeKeys(s string) []Key {
	keys := []Key{}
	for _, r := range s {
		keys = append(keys, Key{Kind: KeyRune, Rune: r})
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
	case tea.KeyPressMsg:
		return p.apply(keysFromMsg(msg))
	case tea.PasteMsg:
		return p.apply(runeKeys(msg.Content))
	}
	return p, nil
}

// apply feeds keys to the Model in order and quits on the first Action.
func (p *program) apply(keys []Key) (tea.Model, tea.Cmd) {
	p.m.CaretOn = true // a key press shows the caret
	for _, k := range keys {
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
	return p, nil
}

func (p *program) View() tea.View {
	v := tea.NewView(strings.TrimRight(p.m.View(p.w, p.h), "\n"))
	v.AltScreen = true
	return v
}
