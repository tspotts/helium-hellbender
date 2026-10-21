// Package picker is the interactive fuzzy picker. Its state and update logic
// (Model, Key, Update, View) never touch the terminal; terminal.go drives them.
package picker

import "github.com/tspotts/helium-hellbender/internal/model"

// SearchFunc runs the Search engine for a raw query string, so the picker
// returns exactly what `sshf search` would.
type SearchFunc func(query string) []model.Host

// KeyKind identifies a decoded key press.
type KeyKind int

const (
	KeyRune KeyKind = iota
	KeyBackspace
	KeyEnter
	KeyUp
	KeyDown
	KeyEsc
	KeyCtrlC
)

// Key is one key press.
type Key struct {
	Kind KeyKind
	Rune rune // for KeyRune
}

// ActionKind is what the driver must do after an Update.
type ActionKind int

const (
	ActionNone ActionKind = iota
	ActionChoose
	ActionCancel
)

// Action is the result of an Update.
type Action struct {
	Kind ActionKind
	Host model.Host
}

// Model is the picker state.
type Model struct {
	Query   string
	Matches []model.Host
	Cursor  int
	Footer  string // e.g. the stale warning; empty for none
	CaretOn bool   // draw the query's caret; the driver blinks it

	search SearchFunc
}

// New returns a picker over the results of search for query.
func New(search SearchFunc, query string) Model {
	m := Model{Query: query, search: search}
	m.refresh()
	return m
}

func (m *Model) refresh() {
	m.Matches = m.search(m.Query)
	if m.Cursor >= len(m.Matches) {
		m.Cursor = len(m.Matches) - 1
	}
	if m.Cursor < 0 {
		m.Cursor = 0
	}
}

// Update applies a key press and returns the new model and any action.
func (m Model) Update(k Key) (Model, Action) {
	switch k.Kind {
	case KeyRune:
		m.Query += string(k.Rune)
		m.refresh()
	case KeyBackspace:
		if r := []rune(m.Query); len(r) > 0 {
			m.Query = string(r[:len(r)-1])
			m.refresh()
		}
	case KeyUp:
		if m.Cursor > 0 {
			m.Cursor--
		}
	case KeyDown:
		if m.Cursor < len(m.Matches)-1 {
			m.Cursor++
		}
	case KeyEsc, KeyCtrlC:
		return m, Action{Kind: ActionCancel}
	case KeyEnter:
		if h, ok := m.Selected(); ok {
			return m, Action{Kind: ActionChoose, Host: h}
		}
	}
	return m, Action{}
}

// Selected is the highlighted Host.
func (m Model) Selected() (model.Host, bool) {
	if m.Cursor < 0 || m.Cursor >= len(m.Matches) {
		return model.Host{}, false
	}
	return m.Matches[m.Cursor], true
}
