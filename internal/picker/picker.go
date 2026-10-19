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
	KeyTab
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
	// Addr is the --addr value to hand to Connect: empty for the default
	// address preference, "name" for the name option, otherwise a literal
	// address.
	Addr string
}

// Model is the picker state.
type Model struct {
	Query   string
	Matches []model.Host
	Cursor  int
	Footer  string // e.g. the stale warning; empty for none

	search SearchFunc
	addr   map[string]int // host name -> index into addrOptions
}

// New returns a picker over the results of search for query.
func New(search SearchFunc, query string) Model {
	m := Model{Query: query, search: search, addr: map[string]int{}}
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
	// copy the map so older Models are not mutated
	addr := make(map[string]int, len(m.addr))
	for k, v := range m.addr {
		addr[k] = v
	}
	m.addr = addr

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
	case KeyTab:
		if h, ok := m.Selected(); ok {
			m.addr[h.Name] = (m.addr[h.Name] + 1) % len(AddrOptions(h))
		}
	case KeyEsc, KeyCtrlC:
		return m, Action{Kind: ActionCancel}
	case KeyEnter:
		if h, ok := m.Selected(); ok {
			return m, Action{Kind: ActionChoose, Host: h, Addr: m.SelectedAddr()}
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

// SelectedAddr is the --addr value for the highlighted Host: "" for the default
// preference, the literal address for an address option, or "name" for the
// name option (so Connect keeps its ssh config handling for the name).
func (m Model) SelectedAddr() string {
	h, ok := m.Selected()
	if !ok {
		return ""
	}
	o := AddrOptions(h)[m.addr[h.Name]]
	if o.Kind == model.KindName {
		return model.KindName
	}
	return o.Value
}

// AddrOption is one entry in the address cycle.
type AddrOption struct {
	Kind  string // address kind, or "default"
	Value string // literal address handed to Connect; empty for default
}

// AddrOptions is the cycle for h: the default preference, each address, then
// the name (unless it is already an address).
func AddrOptions(h model.Host) []AddrOption {
	opts := []AddrOption{{Kind: "default"}}
	seen := map[string]bool{}
	for _, a := range h.Addresses {
		if !seen[a.Value] {
			seen[a.Value] = true
			opts = append(opts, AddrOption{Kind: a.Kind, Value: a.Value})
		}
	}
	if !seen[h.Name] {
		opts = append(opts, AddrOption{Kind: model.KindName, Value: h.Name})
	}
	return opts
}
