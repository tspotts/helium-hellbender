package picker

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// CompleteFunc returns the Choices (search.Completion) of the Filter term at the Caret, best
// first, or none. rest is the Query without that Term; Choices count the Hosts it keeps.
type CompleteFunc func(term, rest string) []search.Completion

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
	// cursor is the Host list Selection from before the box opened, restored on close.
	cursor int

	preview string // Query with the Selection in place of the Term, while open
}

// selected is the Choice the box has selected.
func (c completion) selected() search.Completion { return c.cands[c.sel] }

// SetComplete installs the func that supplies Choices for Tab.
func (m *Model) SetComplete(f CompleteFunc) {
	m.completeFn = f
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
		return "  · previewing " + shown(m.complete.selected())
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

// candidates are the Choices for the Term before the Caret, when the Caret
// is at the end of that Term.
func (m Model) candidates() []search.Completion {
	if m.complete.f == nil {
		return nil
	}
	if _, end := search.TermAt(m.Query, m.Caret); end > m.Caret {
		return nil
	}
	start, term := m.termBeforeCaret()
	r := []rune(m.Query)
	rest := string(r[:start]) + string(r[min(m.Caret, len(r)):])
	return m.shown(m.complete.f(term, rest))
}

// shown is cs as the box lists them under Options.EmptyChoices.
func (m Model) shown(cs []search.Completion) []search.Completion {
	if m.Options.EmptyChoices == settings.EmptyChoicesKeep {
		return cs
	}
	var full, empty []search.Completion
	for _, c := range cs {
		if c.Hosts == 0 {
			empty = append(empty, c)
		} else {
			full = append(full, c)
		}
	}
	if m.Options.EmptyChoices == settings.EmptyChoicesHide {
		return full
	}
	return append(full, empty...)
}

// openBox shows cands for the Term before the Caret, with the first selected.
func (m *Model) openBox(cands []search.Completion) {
	c := &m.complete
	if !c.open {
		c.cursor = m.Cursor
	}
	c.start, c.cur = m.termBeforeCaret()
	c.cands, c.open, c.sel = cands, true, 0
	_, _, _, hasSep := search.SplitTerm(c.cur)
	c.keys = !hasSep
	m.previewSelection()
}

// previewSelection draws the Host list for the Selection of the box: the Query
// with it in place of the Term.
func (m *Model) previewSelection() {
	c := &m.complete
	c.preview, _ = m.replaceTerm(c.cands[c.sel].Term)
	m.Matches = m.search(c.preview)
	m.Cursor = max(min(m.Cursor, len(m.Matches)-1), 0)
}

// replaceTerm is Query with the Term being completed replaced by text, and
// the rune index just past text.
func (m Model) replaceTerm(text string) (string, int) {
	c := m.complete
	r := []rune(m.Query)
	from, to := c.start, min(c.start+utf8.RuneCountInString(c.cur), len(r))
	return string(r[:from]) + text + string(r[to:]), from + utf8.RuneCountInString(text)
}

// closeBox closes the box and goes back to the typed Query's results.
func (m *Model) closeBox() {
	c := &m.complete
	if c.open {
		m.Cursor = c.cursor
	}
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

// tabClosed is Tab with the box closed: one Completion is taken at once; several
// grow the Term to what they all share and open the box.
func (m *Model) tabClosed() {
	cs := m.candidates()
	switch len(cs) {
	case 0:
		return
	case 1:
		m.openBox(cs)
		m.takeChoice()
		return
	}
	_, term := m.termBeforeCaret()
	// "key:" asks to see the values, so it is not grown to guess one
	_, _, value, hasSep := search.SplitTerm(term)
	grows := !hasSep || value != ""
	// the "$" of a value Choice asks for exactly that value, so no prefix keeps it
	if p := strings.TrimRight(commonPrefix(cs), "$"); grows && utf8.RuneCountInString(p) > utf8.RuneCountInString(term) &&
		strings.HasPrefix(strings.ToLower(p), strings.ToLower(term)) {
		m.complete.start, m.complete.cur = m.termBeforeCaret()
		m.setQuery(m.replaceTerm(p))
	}
	m.openBox(cs)
}

// takeChoice takes the Selection of the box. A key is followed by the box on its
// values; a value by a space, unless one already follows.
func (m *Model) takeChoice() {
	c := m.complete
	text := c.selected().Term
	query, caret := m.replaceTerm(text)
	if !c.keys {
		r := []rune(m.Query)
		to := c.start + utf8.RuneCountInString(c.cur)
		if to < len(r) && r[to] == ' ' {
			caret++ // already a space after the Term: move past it instead of adding one
		} else {
			query, caret = m.replaceTerm(text + " ")
		}
	}
	m.closeBox()
	m.setQuery(query, caret)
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
			m.tabClosed()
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
		m.takeChoice()
	case KeyEsc:
		m.closeBox()
	default:
		return false
	}
	return true
}

// gridPageOf is the index of the first Completion on the page holding
// sel, and the rows of the grid for n Completions.
func gridPageOf(sel, n int) (first, rows int) {
	return sel / gridPage * gridPage, min(gridRows, n)
}

// columnFrom is the Selection after a move of dir columns: the same row of the
// next (or previous) column on the page, or its last Completion when it is
// shorter, or sel when there is no such column.
func (m Model) columnFrom(sel, dir int) int {
	n := len(m.complete.cands)
	first, rows := gridPageOf(sel, n)
	col, row := (sel-first)/rows, (sel-first)%rows
	if col += dir; col < 0 || col >= gridCols || first+col*rows >= n {
		return sel
	}
	return min(first+col*rows+row, n-1, first+(col+1)*rows-1)
}

// shown is a Completion's Term as the box draws it. A value Choice's closing "$"
// is what makes it exact, not something to read, so it appears in the Query once
// the Choice is taken and not before. The literal "*" value keeps it: key:* is
// the any-value Term. A value that ends in "$" itself has one more, and loses
// only that one.
func shown(c search.Completion) string {
	_, _, value, ok := search.SplitTerm(strings.TrimPrefix(c.Term, "!"))
	if !ok || value == "*$" {
		return c.Term
	}
	return strings.TrimSuffix(c.Term, "$")
}

// choiceText is how the box draws a Completion: once the key is typed, only the value.
func (m Model) choiceText(c search.Completion) string {
	if key, _, _, ok := search.SplitTerm(m.complete.cur); ok {
		return shown(c)[len(key)+1:]
	}
	return shown(c)
}

// completionHints is the Key hints line while completion is installed.
func (m Model) completionHints() string {
	if m.complete.open {
		return "tab: next  enter: accept  esc: close"
	}
	return m.connectHint() + "  esc: cancel  tab: complete"
}

// completionBox is the lines of the open box for a terminal of the given size.
func (m Model) completionBox(width, height int) []string {
	c := m.complete
	if !c.open || height < boxLineMinHeight {
		return nil
	}
	n, sel := len(c.cands), c.selected()
	if height < boxMinHeight {
		return []string{dimStyle.Render(clip(fmt.Sprintf("  %s · %d/%d · tab: next", shown(sel), c.sel+1, n), width))}
	}
	first, rows := gridPageOf(c.sel, n)
	cell := 0
	for _, cand := range c.cands {
		cell = max(cell, ansi.StringWidth(m.choiceText(cand))+4)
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
			text := clip(m.choiceText(c.cands[i]), cell-2)
			if m.Options.EmptyChoices == settings.EmptyChoicesDim && c.cands[i].Hosts == 0 {
				text = dimStyle.Render(text)
			}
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
	foot := fmt.Sprintf("  %s · %d %s · %d/%d%s · type to narrow", shown(sel), sel.Hosts, hosts, c.sel+1, n, page)
	return append(out, dimStyle.Render(clip(foot, width)))
}
