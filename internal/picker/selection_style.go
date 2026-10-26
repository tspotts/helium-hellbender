package picker

import (
	"strings"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

const (
	barSGR    = "1;38;2;26;26;26;48;2;199;146;234" // dark bold text on the accent colour
	tintSGR   = "48;2;58;42;82"                    // a dim shade of the accent colour
	enterHint = " ⏎ connect"
)

// connectHint is the Key hints' first entry: what Enter does. Under the arrows
// style it names the Host.
func (m Model) connectHint() string {
	if m.Options.SelectionStyle == settings.SelectionStyleArrows {
		if h, ok := m.Selected(); ok {
			return "enter: connect to " + h.Name
		}
	}
	return "enter: connect"
}

// hostRow is row i of the Host list in width cells. Only the Selection's row
// differs from the others, except under the focus style, which dims them.
func (m Model) hostRow(field func(prefix, value string) string, width, i int) string {
	name := m.Matches[i].Name
	selected := i == m.Cursor
	switch m.Options.SelectionStyle {
	case settings.SelectionStyleBar:
		if selected {
			return sgrWrap(padTo(field("▶ ", name), width), barSGR)
		}
	case settings.SelectionStyleFocus:
		if selected {
			return accent.Render("❯ ") + sgrWrap(field("", name), "1")
		}
		return sgrWrap(field("  ", name), "2")
	case settings.SelectionStyleTint:
		if selected {
			return sgrWrap(flushRight(field(accent.Render("▶ "), name), width, "\x1b[2m"+enterHint+"\x1b[m"), tintSGR)
		}
	case settings.SelectionStyleArrows:
		if selected {
			return sgrWrap(flushRight(field(accent.Render("▶ "), name), width, accent.Render("◀ ")), tintSGR)
		}
	default:
		if selected {
			return field(accent.Render("▌ "), name)
		}
	}
	return field("  ", name)
}

// sgrWrap draws line with the SGR parameters sgr, applying them again after
// every reset the line's own Highlight emits so they hold across the whole row.
func sgrWrap(line, sgr string) string {
	on := "\x1b[" + sgr + "m"
	line = strings.ReplaceAll(line, "\x1b[m", "\x1b[m"+on)
	line = strings.ReplaceAll(line, "\x1b[0m", "\x1b[0m"+on)
	return on + line + "\x1b[m"
}

// padTo pads line with spaces to width cells.
func padTo(line string, width int) string {
	return line + strings.Repeat(" ", max(width-cells(line), 0))
}

// flushRight pads line to width cells with right at the end of it, or only
// pads when right does not fit.
func flushRight(line string, width int, right string) string {
	pad := max(width-cells(line), 0)
	if rw := cells(right); rw > 0 && pad >= rw {
		return line + strings.Repeat(" ", pad-rw) + right
	}
	return line + strings.Repeat(" ", pad)
}
