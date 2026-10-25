package picker

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// helpBox is the Help box: the shortcuts helpGroups lists, in a bordered box
// centred over the Picker, in one column or two when the screen is wide enough.
// The Model decides when it is open and takes its keys.
type helpBox struct{ *tview.TextView }

func newHelpBox() *helpBox {
	t := tview.NewTextView().SetDynamicColors(true).SetWrap(false)
	t.SetBorder(true).SetBorderPadding(0, 0, 1, 1)
	return &helpBox{t}
}

// Draw sizes the box to its text and the screen, cutting it to the lines that
// fit, and draws it in the middle. The page it sits on is the whole screen.
func (b *helpBox) Draw(screen tcell.Screen) {
	sw, sh := screen.Size()
	lines := helpLines(sw)
	cells := 0
	for _, l := range lines {
		cells = max(cells, l.cells)
	}
	boxW, boxH := min(sw, cells+helpBoxFrame), min(sh, len(lines)+2)
	var text []string
	for _, l := range lines[:max(boxH-2, 0)] {
		text = append(text, l.text)
	}
	b.SetText(strings.Join(text, "\n"))
	b.SetRect((sw-boxW)/2, (sh-boxH)/2, boxW, boxH)
	b.Blur() // tview draws a focused box in double lines; the Picker's boxes are single
	b.TextView.Draw(screen)
}

// helpLines is the box's text for a screen of width cells: its title, a blank
// line, then the groups.
func helpLines(width int) []styledLine {
	lines := []styledLine{{"[::b]" + tview.Escape(helpTitle) + "[::B]", ansi.StringWidth(helpTitle)}, {}}
	cols := make([][]styledLine, 2)
	for i, g := range helpGroups {
		c := 0
		if width >= helpTwoColsAt && i == len(helpGroups)-1 {
			c = 1
		}
		if len(cols[c]) > 0 {
			cols[c] = append(cols[c], styledLine{})
		}
		cols[c] = append(cols[c], helpGroupText(g)...)
	}
	if len(cols[1]) == 0 {
		return append(lines, cols[0]...)
	}
	for r := range max(len(cols[0]), len(cols[1])) {
		var l, rt styledLine
		if r < len(cols[0]) {
			l = cols[0][r]
		}
		if r < len(cols[1]) {
			rt = cols[1][r]
		}
		lines = append(lines, styledLine{
			l.text + strings.Repeat(" ", helpColCells-l.cells+helpColGap) + rt.text,
			helpColCells + helpColGap + rt.cells,
		})
	}
	return lines
}

// helpGroupText is a group's name in bold, then one line per binding: the keys,
// and the dim description.
func helpGroupText(g helpGroup) []styledLine {
	out := []styledLine{{"[::b]" + tview.Escape(g.name) + "[::B]", ansi.StringWidth(g.name)}}
	for _, b := range g.bindings {
		out = append(out, styledLine{
			tview.Escape(padCells(b.keys, helpKeyCells)) + "  [gray]" + tview.Escape(b.desc) + "[-]",
			helpKeyCells + 2 + ansi.StringWidth(b.desc),
		})
	}
	return out
}
