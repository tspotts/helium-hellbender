package picker

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/search"
)

// CompleteFunc returns the Completions of the Filter term at the Caret, best
// first, or none.
type CompleteFunc func(term string) []search.Completion

// The Completion box is gridCols columns of up to gridRows rows, one page at a
// time, filled down then across. Below boxMinHeight lines it is one line, and
// below boxLineMinHeight it is not drawn.
const (
	gridRows         = 6
	gridCols         = 3
	gridPage         = gridRows * gridCols
	boxMinHeight     = 12
	boxLineMinHeight = 6
	// cellMinWidth is the narrowest a grid column gets.
	cellMinWidth = 8
)

// completion is the state of the Completion box.
type completion struct {
	f CompleteFunc // nil: completion is not installed

	open  bool
	cands []search.Completion
	sel   int
	start int    // rune index in Query where the Term being completed begins
	cur   string // that Term, as it stands in Query
	keys  bool   // the Term has no separator, so cands are keys

	preview string // Query with the Selection in place of the Term, while open
}

// SetComplete installs the func that supplies Completions for Tab.
func (m *Model) SetComplete(f CompleteFunc) {
	m.complete = completion{f: f}
}

// shownQuery is the Query the Host list is drawn for: the Preview while the
// Completion box is open, else what was typed.
func (m Model) shownQuery() string {
	if m.complete.open {
		return m.complete.preview
	}
	return m.Query
}

// previewNote tags the Match count while it counts a Preview.
func (m Model) previewNote() string {
	if m.complete.open {
		return "  · previewing " + m.complete.cands[m.complete.sel].Term
	}
	return ""
}

// termBeforeCaret is where the whitespace-delimited Term before the Caret
// begins, as a rune index, and its text.
func (m Model) termBeforeCaret() (int, string) {
	r := []rune(m.Query)
	start := m.termStart()
	return start, string(r[start:min(m.Caret, len(r))])
}

// candidates are the Completions of the Term before the Caret, when the Caret
// is at the end of that Term.
func (m Model) candidates() []search.Completion {
	if m.complete.f == nil {
		return nil
	}
	if r := []rune(m.Query); m.Caret < len(r) && !unicode.IsSpace(r[m.Caret]) {
		return nil
	}
	_, term := m.termBeforeCaret()
	return m.complete.f(term)
}

// openBox shows cands for the Term before the Caret, with the first selected.
func (m *Model) openBox(cands []search.Completion) {
	c := &m.complete
	c.start, c.cur = m.termBeforeCaret()
	c.cands, c.open, c.sel = cands, true, 0
	c.keys = !strings.ContainsAny(c.cur, ":=")
	m.previewSelection()
}

// previewSelection draws the Host list for the Selection of the box: the Query
// with it in place of the Term.
func (m *Model) previewSelection() {
	c := &m.complete
	r := []rune(m.Query)
	c.preview = string(r[:c.start]) + c.cands[c.sel].Term + string(r[min(c.start+utf8.RuneCountInString(c.cur), len(r)):])
	m.Matches = m.search(c.preview)
	m.Cursor = max(min(m.Cursor, len(m.Matches)-1), 0)
}

// closeBox closes the box and goes back to the typed Query's results.
func (m *Model) closeBox() {
	c := &m.complete
	c.open, c.cands, c.sel, c.preview = false, nil, 0, ""
	m.refresh()
}

// commonPrefix is the longest prefix, ignoring case, that every Completion's
// Term shares, spelled as the first one spells it.
func commonPrefix(cs []search.Completion) string {
	p := []rune(cs[0].Term)
	for _, c := range cs[1:] {
		t := []rune(c.Term)
		n := 0
		for n < len(p) && n < len(t) && unicode.ToLower(p[n]) == unicode.ToLower(t[n]) {
			n++
		}
		p = p[:n]
	}
	return string(p)
}

// tab is Tab with the box closed: one Completion is taken at once; several
// grow the Term to what they all share and open the box.
func (m *Model) tab() {
	cs := m.candidates()
	switch len(cs) {
	case 0:
		return
	case 1:
		m.openBox(cs)
		m.accept()
		return
	}
	_, term := m.termBeforeCaret()
	// "key:" asks to see the values, so it is not grown to guess one
	grows := !strings.HasSuffix(term, ":") && !strings.HasSuffix(term, "=")
	if p := commonPrefix(cs); grows && utf8.RuneCountInString(p) > utf8.RuneCountInString(term) &&
		strings.HasPrefix(strings.ToLower(p), strings.ToLower(term)) {
		r := []rune(m.Query)
		start := m.Caret - utf8.RuneCountInString(term)
		m.setQuery(string(r[:start])+p+string(r[m.Caret:]), start+utf8.RuneCountInString(p))
	}
	m.openBox(cs)
}

// accept takes the Selection of the box. A key is followed by the box on its
// values; a value by a space, unless one already follows.
func (m *Model) accept() {
	c := m.complete
	term := c.cands[c.sel].Term
	r := []rune(m.Query)
	from, to := c.start, min(c.start+utf8.RuneCountInString(c.cur), len(r))
	text := term
	if !c.keys {
		if to < len(r) && r[to] == ' ' {
			to++
		}
		text += " "
	}
	m.closeBox()
	m.setQuery(string(r[:from])+text+string(r[to:]), from+utf8.RuneCountInString(text))
	if c.keys {
		if cs := m.candidates(); len(cs) > 0 {
			m.openBox(cs)
		}
	}
}

// afterEdit settles an open box after a key changed the Query or the Caret:
// an edit that leaves a Term with Completions narrows the box to them; a Caret
// move, an empty Term or no Completions close it.
func (m *Model) afterEdit(edited bool) {
	if _, term := m.termBeforeCaret(); edited && term != "" {
		if cs := m.candidates(); len(cs) > 0 {
			m.openBox(cs)
			return
		}
	}
	m.closeBox()
}

// completeKey handles the keys the Completion box claims, and reports whether
// it did.
func (m *Model) completeKey(k Key) bool {
	c := &m.complete
	if c.f == nil {
		return false
	}
	if !c.open {
		switch k.Kind {
		case KeyTab:
			m.tab()
			return true
		case KeyShiftTab:
			return true
		}
		return false
	}
	n := len(c.cands)
	move := func(to int) {
		c.sel = to
		m.previewSelection()
	}
	switch k.Kind {
	case KeyTab, KeyDown:
		move((c.sel + 1) % n)
	case KeyShiftTab, KeyUp:
		move((c.sel - 1 + n) % n)
	case KeyRight:
		move(m.columnFrom(c.sel, 1))
	case KeyLeft:
		move(m.columnFrom(c.sel, -1))
	case KeyPageDown:
		move(min(c.sel+gridPage, n-1))
	case KeyPageUp:
		move(max(c.sel-gridPage, 0))
	case KeyEnter:
		m.accept()
	case KeyEsc:
		m.closeBox()
	default:
		return false
	}
	return true
}

// gridRowsOf is the rows of the grid for n Completions.
func gridRowsOf(n int) int { return min(gridRows, n) }

// columnFrom is the Selection after a move of dir columns: the same row of the
// next (or previous) column on the page, or its last Completion when it is
// shorter, or sel when there is no such column.
func (m Model) columnFrom(sel, dir int) int {
	n, rows := len(m.complete.cands), gridRowsOf(len(m.complete.cands))
	first := sel / gridPage * gridPage
	col, row := (sel-first)/rows, (sel-first)%rows
	if col += dir; col < 0 || col >= gridCols || first+col*rows >= n {
		return sel
	}
	return min(first+col*rows+row, n-1, first+(col+1)*rows-1)
}

// label is how the box draws a Completion: once the key is typed, only the value.
func (m Model) label(c search.Completion) string {
	if i := strings.IndexAny(m.complete.cur, ":="); i >= 0 {
		return c.Term[i+1:]
	}
	return c.Term
}

// completionHints is the Key hints line while completion is installed.
func (m Model) completionHints() string {
	if m.complete.open {
		return "tab: next  enter: accept  esc: close"
	}
	return "enter: connect  esc: cancel  tab: complete"
}

// completionBox is the lines of the open box for a terminal of the given size.
func (m Model) completionBox(width, height int) []string {
	c := m.complete
	if !c.open || height < boxLineMinHeight {
		return nil
	}
	n, sel := len(c.cands), c.cands[c.sel]
	if height < boxMinHeight {
		return []string{dimStyle.Render(clip(fmt.Sprintf("  %s · %d/%d · tab: next", sel.Term, c.sel+1, n), width))}
	}
	rows := gridRowsOf(n)
	first := c.sel / gridPage * gridPage
	cell := 0
	for _, cand := range c.cands {
		cell = max(cell, ansi.StringWidth(m.label(cand))+4)
	}
	cell = min(cell, max(width/gridCols, cellMinWidth))
	var out []string
	for r := range rows {
		var b strings.Builder
		for col := range gridCols {
			i := first + col*rows + r
			if i >= n {
				break
			}
			text := clip(m.label(c.cands[i]), cell-2)
			pad := strings.Repeat(" ", max(cell-2-ansi.StringWidth(text), 0))
			if i == c.sel {
				b.WriteString(accent.Render("▌ ") + text + pad)
			} else {
				b.WriteString("  " + text + pad)
			}
		}
		if b.Len() > 0 {
			out = append(out, ansi.Truncate(b.String(), width, ""))
		}
	}
	hosts := "hosts"
	if sel.Hosts == 1 {
		hosts = "host"
	}
	page := ""
	if n > gridPage {
		page = fmt.Sprintf(" · page %d/%d", first/gridPage+1, (n+gridPage-1)/gridPage)
	}
	foot := fmt.Sprintf("  %s · %d %s · %d/%d%s · type to narrow", sel.Term, sel.Hosts, hosts, c.sel+1, n, page)
	return append(out, dimStyle.Render(clip(foot, width)))
}
