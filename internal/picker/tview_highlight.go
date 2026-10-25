package picker

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// markedText is s clipped to width cells (with a trailing "~" when cut) and
// escaped for tview, with the runes marked in marks drawn in Highlight style hs
// at animation step phase. The styles are drawn by drawRuns, the same code that
// draws them in the Model's own frames, so a style looks as it always did.
// Clipping is the Picker's own, so a cut never splits a double-width character.
func markedText(hs settings.Highlight, phase int, s string, marks []bool, width int) string {
	rs, marks, cut, ok := clipRunes(s, marks, width)
	if !ok {
		return ""
	}
	return ansiToTview(drawRuns(rs, marks, cut, hs, phase))
}

// sgrPattern is a Select Graphic Rendition escape sequence.
var sgrPattern = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// ansiToTview turns text styled with SGR escape sequences (bold, underline and
// 24-bit or 256-colour foregrounds and backgrounds, which is all the Highlight
// styles use) into tview's colour tags, escaping the text between them. Every
// tag sets the foreground, background, bold and underline explicitly and
// leaves reverse alone, so a row that tview draws in reverse video for the
// Selection stays in it.
func ansiToTview(s string) string {
	var b strings.Builder
	var fg, bg string
	var bold, underline bool
	at := 0
	for _, m := range sgrPattern.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(tview.Escape(s[at:m[0]]))
		at = m[1]
		params := strings.Split(s[m[2]:m[3]], ";")
		for i := 0; i < len(params); i++ {
			switch p := params[i]; p {
			case "", "0":
				fg, bg, bold, underline = "", "", false, false
			case "1":
				bold = true
			case "22":
				bold = false
			case "4":
				underline = true
			case "24":
				underline = false
			case "39":
				fg = ""
			case "49":
				bg = ""
			case "38", "48":
				colour, used := sgrColour(params[i+1:])
				i += used
				if p == "38" {
					fg = colour
				} else {
					bg = colour
				}
			}
		}
		b.WriteString("[" + orDash(fg) + ":" + orDash(bg) + ":" + attrTags(bold, underline) + "]")
	}
	b.WriteString(tview.Escape(s[at:]))
	return b.String()
}

// sgrColour is the colour a 38 or 48 sequence selects, from the parameters
// after it, and how many parameters it used: 2;r;g;b or 5;n.
func sgrColour(params []string) (colour string, used int) {
	switch {
	case len(params) >= 4 && params[0] == "2":
		r, _ := strconv.Atoi(params[1])
		g, _ := strconv.Atoi(params[2])
		b, _ := strconv.Atoi(params[3])
		return fmt.Sprintf("#%02x%02x%02x", r, g, b), 4
	case len(params) >= 2 && params[0] == "5":
		n, _ := strconv.Atoi(params[1])
		return fmt.Sprintf("#%06x", tcell.PaletteColor(n).Hex()), 2
	}
	return "", len(params)
}

func orDash(colour string) string {
	if colour == "" {
		return "-"
	}
	return colour
}

// attrTags sets or clears each of bold and underline.
func attrTags(bold, underline bool) string {
	var b strings.Builder
	for _, a := range []struct {
		on   bool
		flag string
	}{{bold, "b"}, {underline, "u"}} {
		if a.on {
			b.WriteString(a.flag)
		} else {
			b.WriteString(strings.ToUpper(a.flag))
		}
	}
	return b.String()
}

// highlighter is the tviewHL that marks what q matched in style hs at step phase.
func highlighter(q search.Query, hs settings.Highlight, phase int) tviewHL {
	return func(f search.Field, value string, room int) string {
		return markedText(hs, phase, value, q.Highlight(value, f), room)
	}
}

// hostRows is the Host list's table content: a row per Host, its name drawn
// with the Query's matches marked in the Highlight style at the current Phase.
// A row is drawn when the table asks for it, so only the rows on screen cost
// anything and an animation tick only changes phase.
type hostRows struct {
	tview.TableContentReadOnly
	hosts []model.Host
	q     search.Query
	hs    settings.Highlight
	phase int
	room  int // cells a row has, which shuriken uses to place its star
}

func (r *hostRows) GetRowCount() int    { return len(r.hosts) }
func (r *hostRows) GetColumnCount() int { return 1 }

func (r *hostRows) GetCell(row, column int) *tview.TableCell {
	if row < 0 || row >= len(r.hosts) || column != 0 {
		return nil
	}
	name := r.hosts[row].Name
	shape := shapeRow(name, r.q.Highlight(name, search.NameField), r.room)
	return tview.NewTableCell(ansiToTview(shape.draw(r.hs, r.phase))).SetExpansion(1)
}
