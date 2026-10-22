// Package picker is the interactive fuzzy picker. Its state and update logic
// (Model, Key, Update, View) never touch the terminal; terminal.go drives them.
package picker

import (
	"unicode"
	"unicode/utf8"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// SearchFunc runs the Search engine for a raw query string, so the picker
// returns exactly what `hh search` would.
type SearchFunc func(query string) []model.Host

// HintFunc returns the hint to show on the Query line for a raw query string,
// or "" for none.
type HintFunc func(query string) string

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
	KeyLeft
	KeyRight
	KeyHome
	KeyEnd
	KeyDelete
	KeyDeleteWord    // the term before the caret
	KeyDeleteToStart // from the caret back to the start of the query
	KeyDeleteToEnd   // from the caret to the end of the query
	KeyWordLeft
	KeyWordRight
	KeyPageUp   // the Selection up by Page Host list rows
	KeyPageDown // the Selection down by Page Host list rows
	KeyTab      // complete the Filter term at the Caret, or the next Completion
	KeyShiftTab // the previous Completion
)

// Key is one key press.
type Key struct {
	Kind KeyKind
	Rune rune // for KeyRune
	Page int  // for KeyPageUp and KeyPageDown: the Host list rows on screen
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

// Layout is how the Picker arranges the Host list and the Host detail.
type Layout int

const (
	// LayoutStacked puts the Host detail below the Host list.
	LayoutStacked Layout = iota
	// LayoutSideBySide puts the Host detail in a pane right of the Host list,
	// at any terminal width.
	LayoutSideBySide
	// LayoutAuto is LayoutSideBySide when the terminal is at least
	// sideBySideMinWidth wide and LayoutStacked when narrower, decided on every
	// frame.
	LayoutAuto
	// LayoutCount is the number of Layouts, not a Layout; it ends the list so a
	// test can see a Layout the config names do not cover.
	LayoutCount
)

// TileFlow is how the Host detail arranges Source tiles.
type TileFlow int

const (
	// TileFlowStrips fills Tile strips, the tiles in a strip sharing a height.
	TileFlowStrips TileFlow = iota
	// TileFlowColumns draws each tile at its own size in Tile columns, filled
	// greedily and strictly in order.
	TileFlowColumns
	// TileFlowPackedColumns draws each tile at its own size in Tile columns of
	// balanced height, a later small tile filling a gap under an earlier column.
	TileFlowPackedColumns
	// TileFlowCount is the number of Tile flows, not a Tile flow; see LayoutCount.
	TileFlowCount
)

// Model is the picker state.
type Model struct {
	Query    string
	Caret    int // edit position in Query, counted in characters
	Matches  []model.Host
	Cursor   int
	Footer   string // e.g. the stale warning; empty for none
	CaretOn  bool   // draw the query's caret; the driver blinks it
	Layout   Layout
	TileFlow TileFlow

	// EmptyChoices is how the Completion box shows Choices no kept Host has.
	EmptyChoices EmptyChoices

	Highlight HighlightStyle
	Phase     int // animation step of an Animated Highlight; the driver advances it

	search SearchFunc
	hintOf HintFunc
	hint   string // hintOf(Query), kept in step by refresh

	complete completion
}

// New returns a picker over the results of search for query.
func New(search SearchFunc, query string) Model {
	m := Model{Query: query, Caret: utf8.RuneCountInString(query), search: search}
	m.refresh()
	return m
}

// SetHint installs the func that supplies the Query line's hint.
func (m *Model) SetHint(f HintFunc) {
	m.hintOf = f
	m.refresh()
}

func (m *Model) refresh() {
	m.Matches = m.search(m.Query)
	m.hint = ""
	if m.hintOf != nil {
		m.hint = m.hintOf(m.Query)
	}
	if m.Cursor >= len(m.Matches) {
		m.Cursor = len(m.Matches) - 1
	}
	if m.Cursor < 0 {
		m.Cursor = 0
	}
}

// clampCaret is the one place an out-of-range Caret is corrected: below 0
// acts as 0, beyond the end of Query acts as the end.
func (m *Model) clampCaret() {
	m.Caret = min(max(m.Caret, 0), utf8.RuneCountInString(m.Query))
}

func (m *Model) setQuery(q string, caret int) {
	m.Query, m.Caret = q, caret
	m.refresh()
}

// deleteRange removes the characters in [from, to), clamped to the query,
// and leaves the caret at from. Nothing to remove changes nothing.
func (m *Model) deleteRange(from, to int) {
	r := []rune(m.Query)
	from, to = max(from, 0), min(to, len(r))
	if from >= to {
		return
	}
	m.setQuery(string(r[:from])+string(r[to:]), from)
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }

// wordStart is where the word before the caret begins, for the word moves:
// non-word characters are skipped, then the run of letters and digits.
func (m Model) wordStart() int {
	r, i := []rune(m.Query), m.Caret
	for i > 0 && !isWordRune(r[i-1]) {
		i--
	}
	for i > 0 && isWordRune(r[i-1]) {
		i--
	}
	return i
}

// wordEnd is where the word after the caret ends, for the word moves.
func (m Model) wordEnd() int {
	r, i := []rune(m.Query), m.Caret
	for i < len(r) && !isWordRune(r[i]) {
		i++
	}
	for i < len(r) && isWordRune(r[i]) {
		i++
	}
	return i
}

// termStart is where the whitespace-delimited term before the caret begins,
// for Ctrl-W: spaces are skipped, then the run of non-space characters, so
// one press removes a whole key:value filter.
func (m Model) termStart() int {
	r, i := []rune(m.Query), m.Caret
	for i > 0 && unicode.IsSpace(r[i-1]) {
		i--
	}
	for i > 0 && !unicode.IsSpace(r[i-1]) {
		i--
	}
	return i
}

// Update applies a key press and returns the new model and any action.
func (m Model) Update(k Key) (Model, Action) {
	m.clampCaret()
	if m.completeKey(k) {
		return m, Action{}
	}
	query, caret, open := m.Query, m.Caret, m.complete.open
	m, act := m.update(k)
	if open && act.Kind == ActionNone && (m.Query != query || m.Caret != caret) {
		m.afterEdit(m.Query != query)
	}
	return m, act
}

// update applies a key press to the Query, the Caret and the Selection.
func (m Model) update(k Key) (Model, Action) {
	switch k.Kind {
	case KeyRune:
		ch := k.Rune
		switch {
		case ch == '\n' || ch == '\r' || ch == '\t':
			ch = ' '
		case unicode.IsControl(ch):
			return m, Action{}
		}
		r := []rune(m.Query)
		m.setQuery(string(r[:m.Caret])+string(ch)+string(r[m.Caret:]), m.Caret+1)
	case KeyBackspace:
		m.deleteRange(m.Caret-1, m.Caret)
	case KeyDelete:
		m.deleteRange(m.Caret, m.Caret+1)
	case KeyDeleteWord:
		m.deleteRange(m.termStart(), m.Caret)
	case KeyDeleteToStart:
		m.deleteRange(0, m.Caret)
	case KeyDeleteToEnd:
		m.deleteRange(m.Caret, utf8.RuneCountInString(m.Query))
	case KeyLeft:
		m.Caret = max(m.Caret-1, 0)
	case KeyRight:
		m.Caret = min(m.Caret+1, utf8.RuneCountInString(m.Query))
	case KeyHome:
		m.Caret = 0
	case KeyEnd:
		m.Caret = utf8.RuneCountInString(m.Query)
	case KeyWordLeft:
		m.Caret = m.wordStart()
	case KeyWordRight:
		m.Caret = m.wordEnd()
	case KeyUp:
		if m.Cursor > 0 {
			m.Cursor--
		}
	case KeyDown:
		if m.Cursor < len(m.Matches)-1 {
			m.Cursor++
		}
	case KeyPageUp:
		m.Cursor = max(m.Cursor-max(k.Page, 1), 0)
	case KeyPageDown:
		m.Cursor = max(min(m.Cursor+max(k.Page, 1), len(m.Matches)-1), 0)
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
