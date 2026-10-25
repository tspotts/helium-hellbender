package picker

import (
	"math"
	"strings"

	"github.com/rivo/tview"

	"github.com/tspotts/helium-hellbender/internal/search"
)

// markedText is s clipped to width cells (with a trailing "~" when cut) and
// escaped for tview, with the runes marked in marks drawn bold and underlined,
// the default Highlight. The other styles are a later ticket. Clipping is the
// Picker's own, so a cut never splits a double-width character.
func markedText(s string, marks []bool, width int) string {
	rs, marks, cut, ok := clipRunes(s, marks, width)
	if !ok {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && marks[j] == marks[i] {
			j++
		}
		if marks[i] {
			b.WriteString("[::bu]" + tview.Escape(string(rs[i:j])) + "[::BU]")
		} else {
			b.WriteString(tview.Escape(string(rs[i:j])))
		}
		i = j
	}
	if cut {
		b.WriteString("~")
	}
	return b.String()
}

// highlighter is the tviewHL that marks what q matched.
func highlighter(q search.Query) tviewHL {
	return func(f search.Field, value string, room int) string {
		return markedText(value, q.Highlight(value, f), room)
	}
}

// hostName is a Host list row's text: the name with the Query's matches marked.
func hostName(q search.Query, name string) string {
	return markedText(name, q.Highlight(name, search.NameField), math.MaxInt)
}
