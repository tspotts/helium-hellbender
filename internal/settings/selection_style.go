package settings

// SelectionStyle is how the Host list draws the Selection.
type SelectionStyle int

const (
	// SelectionStyleMarker draws a ▌ marker at the left of the Selection's row.
	SelectionStyleMarker SelectionStyle = iota
	// SelectionStyleBar fills the whole row with the accent colour and puts a ▶
	// at its left.
	SelectionStyleBar
	// SelectionStyleFocus puts a ❯ at the left of the row, makes it bold and
	// draws every other row faint.
	SelectionStyleFocus
	// SelectionStyleTint tints the whole row, puts a ▶ at its left and spells out
	// "⏎ connect" at its right.
	SelectionStyleTint
	// SelectionStyleArrows tints the whole row between a ▶ and a ◀, and names the
	// Host in the Key hints: "enter: connect to HOST".
	SelectionStyleArrows

	// selectionStyleCount ends the list; it is not a SelectionStyle.
	selectionStyleCount
)

// DefaultSelectionStyle is the SelectionStyle when picker_selection is not set.
const DefaultSelectionStyle = SelectionStyleMarker

// selectionStyleNames are the picker_selection names, indexed by SelectionStyle.
var selectionStyleNames = [selectionStyleCount]string{
	SelectionStyleMarker: "marker",
	SelectionStyleBar:    "bar",
	SelectionStyleFocus:  "focus",
	SelectionStyleTint:   "tint",
	SelectionStyleArrows: "arrows",
}

// String is the SelectionStyle's picker_selection name; empty for a value that is not one.
func (s SelectionStyle) String() string {
	if s < 0 || s >= selectionStyleCount {
		return ""
	}
	return selectionStyleNames[s]
}

// SelectionStyleNames are the valid picker_selection values, in docs order.
func SelectionStyleNames() []string {
	return append([]string(nil), selectionStyleNames[:]...)
}

// ParseSelectionStyle resolves a picker_selection name.
func ParseSelectionStyle(name string) (SelectionStyle, error) {
	for s, n := range selectionStyleNames {
		if n == name {
			return SelectionStyle(s), nil
		}
	}
	return DefaultSelectionStyle, unknown("picker_selection", "style", name, selectionStyleNames[:])
}
