package picker

import (
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"
)

// Run drives m on the terminal: it reads keys from in (a TTY), draws to out
// (a TTY) and returns when the user chooses a Host or cancels. The Model and
// the frame writer are tested; this shell around them is not (no pty tests).
//
// bubbletea reads the keys and runs the timers, but the Picker draws its own
// frames (#297): bubbletea's renderer parsed every frame into cells to diff
// them, which was over half of an Animated Highlight's CPU. WithoutRenderer
// also skips the raw mode, so Run sets and restores it, and the alt screen,
// cursor and bracketed paste, itself.
func Run(m Model, in *os.File, out io.Writer) (Action, error) {
	m.CaretOn = true
	p := &program{m: m, w: 80, h: 24, sink: &frameSink{fw: newFrameWriter(), out: colorprofile.NewWriter(out, os.Environ())}}
	p.startSync()
	if old, err := term.MakeRaw(in.Fd()); err == nil {
		defer term.Restore(in.Fd(), old)
	}
	io.WriteString(out, "\x1b[?1049h\x1b[?25l\x1b[?2004h")
	defer io.WriteString(out, "\x1b[m\x1b[?2026l\x1b[?2004l\x1b[?25h\x1b[?1049l")
	prog := tea.NewProgram(p, tea.WithInput(in), tea.WithOutput(out), tea.WithoutRenderer())
	// Without a renderer bubbletea does not know the terminal's size either (it
	// reports 0x0 and sends no resize), so Run reads it and watches SIGWINCH.
	if f, ok := out.(*os.File); ok {
		if w, h, err := term.GetSize(f.Fd()); err == nil && w > 0 && h > 0 {
			p.w, p.h = w, h
		}
		winch := make(chan os.Signal, 1)
		signal.Notify(winch, syscall.SIGWINCH)
		winch <- syscall.SIGWINCH // the size may have changed since it was read above
		done := make(chan struct{})
		defer close(done)
		defer signal.Stop(winch)
		go func() {
			for {
				select {
				case <-winch:
					if w, h, err := term.GetSize(f.Fd()); err == nil && w > 0 && h > 0 {
						prog.Send(tea.WindowSizeMsg{Width: w, Height: h})
					}
				case <-done:
					return
				}
			}
		}()
	}
	final, err := prog.Run()
	if err != nil {
		return Action{Kind: ActionCancel}, err
	}
	return final.(*program).act, nil
}

// frameSink is what a program draws its frames to.
type frameSink struct {
	fw  *frameWriter
	out io.Writer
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
		case 't':
			return Key{Kind: KeyTheme}, true
		case 'o':
			return Key{Kind: KeySearchCommand}, true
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
	case tea.KeyF2:
		return Key{Kind: KeyTheme}, true
	case tea.KeyF3:
		return Key{Kind: KeySearchCommand}, true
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
	sink *frameSink // nil in tests, which read the Model instead

	// shimmering is whether a shimmerMsg is pending. The Theme modal can
	// preview a Highlight onto or off an animated one, so the timer follows the
	// Highlight in force rather than the one the Picker started with.
	shimmering bool

	// seenHeld is whether the Sync was seen running since it last ended;
	// spawned is the exit of the background Sync this run started, until that
	// Sync has been dealt with.
	seenHeld bool
	spawned  <-chan struct{}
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
	cmds := []tea.Cmd{blink()}
	if Animated(p.m.Options.Highlight) {
		p.shimmering = true
		cmds = append(cmds, shimmer())
	}
	if p.m.Sync != nil {
		cmds = append(cmds, syncTick())
	}
	return tea.Batch(cmds...)
}

func (p *program) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	model, cmd := p.update(msg)
	p.draw()
	return model, cmd
}

func (p *program) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case blinkMsg:
		p.m.CaretOn = !p.m.CaretOn
		return p, blink()
	case shimmerMsg:
		p.m.Phase++
		if !Animated(p.m.Options.Highlight) {
			p.shimmering = false
			return p, nil
		}
		return p, shimmer()
	case syncMsg:
		if p.m.Sync == nil {
			return p, nil
		}
		p.checkSync()
		return p, syncTick()
	case tea.WindowSizeMsg:
		if msg.Width > 0 && msg.Height > 0 { // bubbletea starts us with 0x0, see Run
			p.w, p.h = msg.Width, msg.Height
		}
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
	if !p.shimmering && Animated(p.m.Options.Highlight) {
		p.shimmering = true
		return p, shimmer()
	}
	return p, nil
}

// draw writes the Model's frame over the last one.
func (p *program) draw() {
	if p.sink == nil {
		return
	}
	lines := strings.Split(strings.TrimRight(p.m.View(p.w, p.h), "\n"), "\n")
	if out := p.sink.fw.Write(lines, p.w, p.h); out != "" {
		// Mode 2026: the terminal holds its redraw until the frame is complete.
		// One that does not know it ignores it.
		io.WriteString(p.sink.out, "\x1b[?2026h"+out+"\x1b[?2026l")
	}
}

// View is empty: the program draws its own frames, see draw.
func (p *program) View() tea.View { return tea.NewView("") }
