// Package picker is the interactive fuzzy picker. Its state and update logic
// (Model, Key, Update, View) never touch the terminal; terminal.go drives them.
package picker

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// SearchFunc runs the Search engine for a raw query string, so the picker
// returns exactly what `hh search` would.
type SearchFunc func(query string) []model.Host

// HintFunc returns the hint to show on the Query line for a raw query string,
// or "" for none.
type HintFunc func(query string) string

// KeyKind identifies a decoded key press.
type KeyKind int

// The KeyKinds. KeyRune is a printable character, carried in Key.Rune.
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
	KeyHelp     // open or close the Help box (F1)
	KeyTheme    // open the Theme modal (ctrl-t, F2)
	KeySearch   // leave the Picker with the Query, for `hh search` (F3); does nothing while the Query is empty
	KeyExec     // leave the Picker with the Query, for `hh exec` (F4); does nothing while the Query is empty
)

// Key is one key press.
type Key struct {
	Kind KeyKind
	Rune rune // for KeyRune
	Page int  // for KeyPageUp and KeyPageDown: the Host list rows on screen
}

// ActionKind is what the driver must do after an Update.
type ActionKind int

// The ActionKinds: nothing to do, choose the Selection, cancel, or hand the
// Query over to `hh search` or `hh exec`.
const (
	ActionNone ActionKind = iota
	ActionChoose
	ActionCancel
	ActionSearch // Query holds the text to search for
	ActionExec   // Query holds the Terms to run a Remote command on
)

// Action is the result of an Update.
type Action struct {
	Kind  ActionKind
	Host  model.Host
	Query string // for ActionSearch and ActionExec: the Query as it stood
}

// Model is the picker state.
type Model struct {
	Query    string
	Caret    int // edit position in Query, counted in characters
	Matches  []model.Host
	Cursor   int
	Footer   string // e.g. the stale warning; empty for none
	Syncing  bool   // a Sync is running; the Footer says so
	Sync     *SyncWatch
	CaretOn  bool // draw the query's caret; the driver blinks it
	HelpOpen bool // the Help box is drawn over the Picker and takes the keys

	// Options are the resolved enum settings; the zero value is the defaults.
	Options settings.PickerOptions

	// SaveTheme is what Enter in the Theme modal calls; nil means the Picker
	// has no config file to save to.
	SaveTheme SaveThemeFunc

	Phase int // animation step of an Animated Highlight; the driver advances it

	search SearchFunc
	hintOf HintFunc
	hint   string // hintOf(Query), kept in step by refresh

	complete   completion
	completeFn CompleteFunc // what SetComplete installed, kept for SetAutocomplete to turn on again
	theme      *themeModal  // the Theme modal; nil when closed

	layouts  *layoutCache // Host detail lines already drawn; shared by the copies of the Model
	rowCache *rowCache    // shared by copies of the Model; nil caches nothing
}

// New returns a picker over the results of search for query.
func New(search SearchFunc, query string) Model {
	m := Model{Query: query, Caret: utf8.RuneCountInString(query), search: search, layouts: &layoutCache{}, rowCache: &rowCache{}}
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

// termStart is where the Term before the Caret begins, for Ctrl-W: one press
// removes a whole key:value filter. Search owns what a Term is.
func (m Model) termStart() int {
	start, _ := search.TermAt(m.Query, m.Caret)
	return start
}

// Update applies a key press and returns the new model and any action.
func (m Model) Update(k Key) (Model, Action) {
	m.clampCaret()
	if m.theme != nil {
		return m.themeKey(k), Action{}
	}
	if m.HelpOpen {
		return m.helpKey(k), Action{}
	}
	if k.Kind == KeyTheme {
		return m.openTheme(), Action{}
	}
	if k.Kind == KeyHelp || (k.Kind == KeyRune && k.Rune == '?' && m.Query == "") {
		m.HelpOpen = true
		return m, Action{}
	}
	if k.Kind == KeySearch {
		if strings.TrimSpace(m.Query) == "" {
			return m, Action{} // a bare "hh search" would say nothing
		}
		return m, Action{Kind: ActionSearch, Query: m.Query}
	}
	if k.Kind == KeyExec {
		if strings.TrimSpace(m.Query) == "" {
			return m, Action{} // a bare "hh exec" would run on no Query at all
		}
		return m, Action{Kind: ActionExec, Query: m.Query}
	}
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
