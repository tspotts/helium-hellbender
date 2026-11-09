package picker

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// SaveThemeFunc writes the Settings the user changed in the Theme modal to the
// config file and returns where it wrote them.
type SaveThemeFunc func(changes []settings.Change) (dest string, err error)

// themeRow is one Setting the Theme modal changes. Values are previewed by
// writing them into the Model, so the Picker behind the modal is the preview.
type themeRow struct {
	key    string
	names  []string // the values, in docs order; these are the TOML values too
	quoted bool     // a string in the config file, not a bool
	get    func(Model) string
	set    func(*Model, string)
}

var themeRows = []themeRow{
	{"tile_flow", settings.TileFlowNames(), true,
		func(m Model) string { return m.Options.TileFlow.String() },
		func(m *Model, n string) { m.Options.TileFlow, _ = settings.ParseTileFlow(n) }},
	{"picker_layout", settings.LayoutNames(), true,
		func(m Model) string { return m.Options.Layout.String() },
		func(m *Model, n string) { m.Options.Layout, _ = settings.ParseLayout(n) }},
	{"picker_selection", settings.SelectionStyleNames(), true,
		func(m Model) string { return m.Options.SelectionStyle.String() },
		func(m *Model, n string) { m.Options.SelectionStyle, _ = settings.ParseSelectionStyle(n) }},
	{"picker_highlight", settings.HighlightNames(), true,
		func(m Model) string { return m.Options.Highlight.String() },
		func(m *Model, n string) { m.Options.Highlight, _ = settings.ParseHighlight(n) }},
	{"picker_autocomplete", []string{"true", "false"}, false,
		func(m Model) string { return strconv.FormatBool(m.Autocomplete()) },
		func(m *Model, n string) { m.SetAutocomplete(n == "true") }},
	{"picker_empty_choices", settings.EmptyChoicesNames(), true,
		func(m Model) string { return m.Options.EmptyChoices.String() },
		func(m *Model, n string) { m.Options.EmptyChoices, _ = settings.ParseEmptyChoices(n) }},
}

// themeBlurbs say what a value does, by "key=value". The picker_highlight
// values have too many for this; themeBlurb describes them by kind.
var themeBlurbs = map[string]string{
	"picker_layout=stacked":      "Host detail below the Host list",
	"picker_layout=side-by-side": "Host detail in a pane to the right",
	"picker_layout=auto":         "side by side at 100 columns or more, else stacked",
	"picker_selection=marker":    "a ▌ at the left of the row",
	"picker_selection=bar":       "the row filled with the accent colour",
	"picker_selection=focus":     "a ❯ and bold; every other row faint",
	"picker_selection=tint":      "the row tinted, with ⏎ connect",
	"picker_selection=arrows":    "the row tinted between ▶ and ◀",
	"tile_flow=strips":           "tiles in strips that share a height",
	"tile_flow=columns":          "tiles at their own size, in columns",
	"tile_flow=packed-columns":   "columns, each tile in the shortest one",
	"picker_empty_choices=dim":   "faint, after the other Choices",
	"picker_empty_choices=hide":  "left out of the Completion box",
	"picker_empty_choices=keep":  "shown like any other Choice",
	"picker_autocomplete=true":   "Tab completes Filter terms",
	"picker_autocomplete=false":  "Tab does not complete",
}

func themeBlurb(r themeRow, name string) string {
	if b, ok := themeBlurbs[r.key+"="+name]; ok {
		return b
	}
	if r.key != "picker_highlight" {
		return ""
	}
	kind := "static"
	if h, err := settings.ParseHighlight(name); err == nil && Animated(h) {
		kind = "animated"
	}
	return fmt.Sprintf("%s, %d of %d", kind, slices.Index(r.names, name)+1, len(r.names))
}

// themeModal is the open Theme modal.
type themeModal struct {
	row      int      // the focused row, an index into themeRows
	original []string // each row's value when the modal opened: what Esc and r put back
	status   string   // why the last Enter did not save
}

// ThemeOpen reports whether the Theme modal is drawn over the Picker.
func (m Model) ThemeOpen() bool { return m.theme != nil }

// SetAutocomplete turns Tab completion on or off. It needs the func
// SetComplete installed, and closes the Completion box.
func (m *Model) SetAutocomplete(on bool) {
	m.complete = completion{}
	if on {
		m.complete.f = m.completeFn
	}
}

// Autocomplete reports whether Tab completion is on.
func (m Model) Autocomplete() bool { return m.complete.f != nil }

func (m Model) openTheme() Model {
	t := &themeModal{original: make([]string, len(themeRows))}
	for i, r := range themeRows {
		t.original[i] = r.get(m)
	}
	m.theme = t
	return m
}

// revertTheme puts every row back to its value when the modal opened.
func (m Model) revertTheme() Model {
	for i, r := range themeRows {
		r.set(&m, m.theme.original[i])
	}
	return m
}

// themeKey is the Theme modal's own key handling: it takes every key, and a
// key it does not use does nothing.
func (m Model) themeKey(k Key) Model {
	t := *m.theme
	t.status = ""
	m.theme = &t
	wrap := func(i, n int) int { return ((i % n) + n) % n }
	value := func(d int) {
		r := themeRows[t.row]
		r.set(&m, r.names[wrap(slices.Index(r.names, r.get(m))+d, len(r.names))])
	}
	switch k.Kind {
	case KeyEsc, KeyCtrlC, KeyTheme:
		m = m.revertTheme()
		m.theme = nil
	case KeyEnter:
		return m.saveTheme()
	case KeyUp, KeyShiftTab:
		t.row = wrap(t.row-1, len(themeRows))
	case KeyDown, KeyTab:
		t.row = wrap(t.row+1, len(themeRows))
	case KeyLeft:
		value(-1)
	case KeyRight:
		value(1)
	case KeyPageUp:
		value(-8)
	case KeyPageDown:
		value(8)
	case KeyRune:
		if k.Rune == 'r' {
			m = m.revertTheme()
		}
	}
	return m
}

// saveTheme writes what differs from when the modal opened, and only that:
// a Setting a flag set for this run is not saved unless the user changed it
// here. It closes the modal, or says on it why it did not save.
func (m Model) saveTheme() Model {
	t := *m.theme
	var changes []settings.Change
	for i, r := range themeRows {
		v := r.get(m)
		if v == t.original[i] {
			continue
		}
		if r.quoted {
			v = strconv.Quote(v)
		}
		changes = append(changes, settings.Change{Key: r.key, Value: v})
	}
	if len(changes) == 0 {
		m.theme = nil
		return m
	}
	if m.SaveTheme == nil {
		t.status = "no config file to save to"
		m.theme = &t
		return m
	}
	dest, err := m.SaveTheme(changes)
	if err != nil {
		t.status = "not saved: " + err.Error()
		m.theme = &t
		return m
	}
	msg := "theme saved to " + dest
	if m.Footer != "" {
		msg += "  " + m.Footer
	}
	m.Footer = msg
	m.theme = nil
	return m
}

// themeOverlay draws the Theme modal centred over screen, the Picker's own
// frame, which is already drawn with the previewed Options. The box is cut to
// the lines that fit.
func (m Model) themeOverlay(screen string, width, height int) string {
	width = max(width, 20)
	t := m.theme
	bold, faint := lipgloss.NewStyle().Bold(true), lipgloss.NewStyle().Faint(true)

	changed := 0
	var rows []string
	for i, r := range themeRows {
		v := r.get(m)
		mark := " "
		if v != t.original[i] {
			mark = "●"
			changed++
		}
		row := fmt.Sprintf("%s %-20s ‹ %-14s ›", mark, r.key, v)
		if i == t.row {
			row = lipgloss.NewStyle().Reverse(true).Render(row)
		}
		rows = append(rows, row)
	}
	r := themeRows[t.row]
	lines := []string{bold.Render(fmt.Sprintf("Theme  (%d changed)", changed)), ""}
	lines = append(lines, rows...)
	lines = append(lines, "", lipgloss.NewStyle().Italic(true).Render(themeBlurb(r, r.get(m))))
	if t.status != "" {
		lines = append(lines, bold.Render(t.status))
	}
	lines = append(lines, "",
		faint.Render("↑↓ setting  ←→ value  pgup/pgdn ±8"),
		faint.Render("enter save  r reset  esc revert"))

	inner := strings.Join(lines, "\n")
	boxW := min(width, lipgloss.Width(inner)+helpBoxFrame)
	box := strings.Split(lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1).
		Width(boxW).MaxWidth(boxW).Render(inner), "\n")
	if len(box) > height {
		box = box[:max(height, 0)]
	}
	base := strings.Split(strings.TrimRight(screen, "\n"), "\n")
	for len(base) < height {
		base = append(base, "")
	}
	top, left := (height-len(box))/2, (width-boxW)/2
	for i, l := range box {
		row := padCells(base[top+i], width)
		base[top+i] = ansi.Truncate(row, left, "") + padCells(l, boxW) + ansi.TruncateLeft(row, left+boxW, "")
	}
	return strings.Join(base[:height], "\n") + "\n"
}
