package picker

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// helpBinding is one row of the Help box: the keys that do it, and what it does.
type helpBinding struct{ keys, desc string }

type helpGroup struct {
	name     string
	bindings []helpBinding
}

// helpGroups are the shortcuts keyFromMsg decodes, as the Help box lists them.
var helpGroups = []helpGroup{
	{"Choose", []helpBinding{
		{"enter", "connect to the selected Host"},
		{"esc, ctrl-c", "cancel"},
		{"?, F1", "this help (? if Query empty)"},
		{"ctrl-t, F2", "change the theme"},
		{"F3", "leave with an hh search line"},
		{"F4", "leave with an hh exec line"},
	}},
	{"Move", []helpBinding{
		{"up, ctrl-p", "previous Host"},
		{"down, ctrl-n", "next Host"},
		{"pgup", "up one page"},
		{"pgdn", "down one page"},
	}},
	{"Complete", []helpBinding{
		{"tab", "complete the term, then next"},
		{"shift-tab", "previous Completion"},
		{"enter", "accept the Completion"},
		{"esc", "close the Completion box"},
	}},
	{"Edit the Query", []helpBinding{
		{"left, ctrl-b", "back one character"},
		{"right, ctrl-f", "forward one character"},
		{"alt-b, ctrl-left", "back one word"},
		{"alt-f, ctrl-right", "forward one word"},
		{"home, ctrl-a", "start of the Query"},
		{"end, ctrl-e", "end of the Query"},
		{"backspace", "delete before the Caret"},
		{"delete, ctrl-d", "delete at the Caret"},
		{"ctrl-w", "delete the Filter term"},
		{"ctrl-u", "delete to the start"},
		{"ctrl-k", "delete to the end"},
	}},
}

const (
	helpKeyCells  = 18
	helpColCells  = 48 // a column: keys, two spaces, the description
	helpColGap    = 3
	helpBoxFrame  = 4 // border and padding, both sides
	helpTwoColsAt = 2*helpColCells + helpColGap + helpBoxFrame + 4
)

// helpTitle names the box and says how to leave it.
const helpTitle = "Keyboard shortcuts  (esc: close)"

// helpHint is the Key hint that opens the Help box: ? is typed into a
// non-empty Query, so then only F1 works.
func (m Model) helpHint() string {
	if m.Query == "" {
		return "?: help"
	}
	return "F1: help"
}

// helpKey is the Help box's own key handling: it closes on Esc, Ctrl-C, F1, ?
// and q, and every other key does nothing.
func (m Model) helpKey(k Key) Model {
	switch k.Kind {
	case KeyEsc, KeyCtrlC, KeyHelp:
		m.HelpOpen = false
	case KeyRune:
		if k.Rune == '?' || k.Rune == 'q' {
			m.HelpOpen = false
		}
	}
	return m
}

func helpGroupLines(g helpGroup) []string {
	out := []string{lipgloss.NewStyle().Bold(true).Render(g.name)}
	for _, b := range g.bindings {
		out = append(out, padCells(b.keys, helpKeyCells)+"  "+dimStyle.Render(b.desc))
	}
	return out
}

func padCells(s string, n int) string {
	if d := n - ansi.StringWidth(s); d > 0 {
		return s + strings.Repeat(" ", d)
	}
	return ansi.Truncate(s, n, "")
}

// helpColumns lays the groups out in one column, or two when width allows.
func helpColumns(width int) []string {
	cols := make([][]string, 2)
	for i, g := range helpGroups {
		c := 0
		if width >= helpTwoColsAt && i == len(helpGroups)-1 {
			c = 1
		}
		if len(cols[c]) > 0 {
			cols[c] = append(cols[c], "")
		}
		cols[c] = append(cols[c], helpGroupLines(g)...)
	}
	if len(cols[1]) == 0 {
		return cols[0]
	}
	var out []string
	for r := range max(len(cols[0]), len(cols[1])) {
		l, rt := "", ""
		if r < len(cols[0]) {
			l = cols[0][r]
		}
		if r < len(cols[1]) {
			rt = cols[1][r]
		}
		out = append(out, padCells(l, helpColCells)+strings.Repeat(" ", helpColGap)+rt)
	}
	return out
}

// helpOverlay draws the Help box centred over base, the Picker's screen, in a
// terminal of the given size. The box is cut to the lines that fit.
func helpOverlay(base string, width, height int) string {
	width = max(width, 20)
	body := helpColumns(width)
	inner := lipgloss.NewStyle().Bold(true).Render(helpTitle) + "\n\n" + strings.Join(body, "\n")
	boxW := min(width, lipgloss.Width(inner)+helpBoxFrame)
	box := strings.Split(lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).
		Width(boxW).MaxWidth(boxW).Render(inner), "\n")
	if len(box) > height {
		box = box[:max(height, 0)]
	}
	rows := strings.Split(strings.TrimRight(base, "\n"), "\n")
	for len(rows) < height {
		rows = append(rows, "")
	}
	top, left := (height-len(box))/2, (width-boxW)/2
	for i, l := range box {
		row := padCells(rows[top+i], width)
		rows[top+i] = ansi.Truncate(row, left, "") + padCells(l, boxW) + ansi.TruncateLeft(row, left+boxW, "")
	}
	return strings.Join(rows[:height], "\n") + "\n"
}
