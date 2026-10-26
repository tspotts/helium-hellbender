package picker

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/tview"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// completionText is the Completion box for a w by h screen as tview text, one
// entry per line, or none while it is closed or h is too small for it. It lays
// out what Model.completionBox lays out, with each Choice's Host count beside it,
// and leaves the Choices, paging and Selection to the Model.
func (m Model) completionText(w, h int) []string {
	c := m.complete
	if !c.open || h < boxLineMinHeight {
		return nil
	}
	n, sel := len(c.cands), c.selected()
	if h < boxMinHeight {
		return []string{"[::d]" + tview.Escape(clip(fmt.Sprintf("  %s · %d/%d · tab: next", sel.Term, c.sel+1, n), w)) + "[-:-:-]"}
	}
	first, rows := gridPageOf(c.sel, n)
	textW, countW := 0, 0
	for _, cand := range c.cands {
		textW = max(textW, ansi.StringWidth(m.choiceText(cand)))
		countW = max(countW, len(fmt.Sprint(cand.Hosts)))
	}
	// A column is the marker, the text, a space, the count and a gap of two.
	cell := min(2+textW+1+countW+2, max(w/gridCols, cellMinWidth))
	room := max(cell-2-1-countW-2, 1)
	var out []string
	for r := range rows {
		var b strings.Builder
		for col := range gridCols {
			i := first + col*rows + r
			if i >= n {
				break
			}
			text := clip(m.choiceText(c.cands[i]), room)
			body := tview.Escape(text) + strings.Repeat(" ", max(room-ansi.StringWidth(text), 0)) +
				fmt.Sprintf(" %*d  ", countW, c.cands[i].Hosts)
			if m.Options.EmptyChoices == settings.EmptyChoicesDim && c.cands[i].Hosts == 0 {
				body = "[::d]" + body + "[-:-:-]"
			}
			if i == c.sel {
				b.WriteString("[#C792EA::b]▌ [-:-:-]" + body)
			} else {
				b.WriteString("  " + body)
			}
		}
		if b.Len() > 0 {
			out = append(out, b.String())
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
	return append(out, "[::d]"+tview.Escape(clip(foot, w))+"[-:-:-]")
}
