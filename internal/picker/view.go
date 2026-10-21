package picker

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
)

// Matched characters are drawn bold and underlined, which survives terminals
// and themes where colour does not.
var hlStyle = lipgloss.NewStyle().Bold(true).Underline(true)

var (
	dimStyle   = lipgloss.NewStyle().Faint(true)
	boldStyle  = lipgloss.NewStyle().Bold(true)
	accent     = lipgloss.NewStyle().Foreground(lipgloss.Color("#C792EA")).Bold(true)
	winStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("#FFD866")).Bold(true)
	staleStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B6B")).Bold(true)
)

// sourceColors tints a Source's tile by its type; other types are grey.
var sourceColors = map[string]lipgloss.Color{
	"gcp": "#4285F4", "chef": "#F18B21", "inventory": "#3FB950",
}

func sourceColor(typ string) lipgloss.Color {
	if c, ok := sourceColors[typ]; ok {
		return c
	}
	return "#888888"
}

const (
	tileMinWidth = 26
	tileGap      = 1
	listMinRows  = 3
)

// tileRow is one value a Source reports. Won marks the value the merged Host
// shows, as opposed to one a higher-priority Source overrode.
type tileRow struct {
	Field, Value string
	Won          bool
}

// tile is everything one Source (Scope) says about a Host.
type tile struct {
	Source, Type, Scope string
	Stale               bool
	Rows                []tileRow
}

// labelsField is the Field of a tile's one grouped row of labels, whose Value
// is the labels joined by ", ".
const labelsField = "labels"

var scalarFields = []string{"environment", "os", "ssh_user", "ssh_port"}

// sourceTiles returns one tile per Source of h: its scalar Observations first,
// then its attributes in key order.
func sourceTiles(h model.Host) []tile {
	var out []tile
	for _, p := range h.Sources {
		t := tile{Source: p.Source, Type: p.SourceType, Scope: p.Scope, Stale: p.Stale}
		for _, f := range scalarFields {
			for i, o := range h.Observed[f] {
				if o.Provenance.Source == p.Source && o.Provenance.Scope == p.Scope {
					t.Rows = append(t.Rows, tileRow{f, o.Value, i == 0})
				}
			}
		}
		for _, a := range p.Addresses {
			t.Rows = append(t.Rows, tileRow{a.Kind, a.Value, true})
		}
		if len(p.Labels) > 0 {
			t.Rows = append(t.Rows, tileRow{labelsField, strings.Join(p.Labels, ", "), true})
		}
		keys := make([]string, 0, len(p.Attributes))
		for k := range p.Attributes {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			t.Rows = append(t.Rows, tileRow{k, p.Attributes[k], h.Attributes[k] == p.Attributes[k]})
		}
		out = append(out, t)
	}
	return out
}

// View renders the picker for a terminal of the given size, using "\n" line
// breaks: the query prompt, one line per Host, the highlighted Host's header
// and one provenance tile per Source, and the footer.
func (m Model) View(width, height int) string {
	if width < 20 {
		width = 20
	}
	if height < 8 {
		height = 8
	}
	q := search.Parse(m.Query)
	var b strings.Builder
	line := func(s string) { b.WriteString(s + "\n") }
	// field is prefix plus value with the query's matches in value marked,
	// clipped to the width as a whole.
	field := func(prefix, value string, subsequence bool) string {
		room := width - lipgloss.Width(prefix)
		if room < 0 {
			room = 0
		}
		return prefix + highlight(value, q.Highlight(value, subsequence), room)
	}

	h, selected := m.Selected()
	var detail []string
	if selected {
		hl := func(value string, room int) string { return highlight(value, q.Highlight(value, false), room) }
		detail = m.detail(h, width, height, field, hl)
	}

	line(accent.Render("❯ ") + m.queryWindow(width-2))
	line(dimStyle.Render(fmt.Sprintf("  %d/%d", len(m.Matches), len(m.Matches))))

	listRows := height - 2 - len(detail) - 2 - m.footerLines()
	if listRows < listMinRows {
		listRows = listMinRows
	}
	start := 0
	if m.Cursor >= listRows {
		start = m.Cursor - listRows + 1
	}
	for i := start; i < len(m.Matches) && i < start+listRows; i++ {
		marker := "  "
		if i == m.Cursor {
			marker = accent.Render("▌ ")
		}
		line(field(marker, m.Matches[i].Name, true))
	}

	b.WriteString("\n")
	for _, l := range detail {
		line(l)
	}
	if m.Footer != "" {
		line(clip(m.Footer, width))
	}
	line(dimStyle.Render("enter: connect  esc: cancel"))
	return b.String()
}

func (m Model) footerLines() int {
	if m.Footer == "" {
		return 0
	}
	return 1
}

// detail is the header and tiles for h, as lines.
func (m Model) detail(h model.Host, width, height int, field func(prefix, value string, subsequence bool) string, hl hlFunc) []string {
	lines := []string{boldStyle.Render(field("", h.Name, true))}
	if len(h.Aliases) > 0 {
		lines[0] += dimStyle.Render("  aka " + strings.Join(h.Aliases, ", "))
	}
	lines = append(lines, dimStyle.Render("★ value this Host uses  · value another Source overrode"))
	maxRows := height - 14
	if maxRows < 3 {
		maxRows = 3
	}
	return append(lines, strings.Split(renderTiles(sourceTiles(h), width, maxRows, hl), "\n")...)
}

// renderTiles lays the tiles side by side. Tiles that do not fit in width are
// summarised in a trailing line rather than squeezed below tileMinWidth.
func renderTiles(tiles []tile, width, maxRows int, hl hlFunc) string {
	if len(tiles) == 0 {
		return dimStyle.Render("no sources")
	}
	fit := (width + tileGap) / (tileMinWidth + tileGap)
	if fit < 1 {
		fit = 1
	}
	shown := tiles
	if len(shown) > fit {
		shown = shown[:fit]
	}
	w := (width - tileGap*(len(shown)-1)) / len(shown)
	cards := make([]string, 0, 2*len(shown))
	for i, t := range shown {
		if i > 0 {
			cards = append(cards, strings.Repeat(" ", tileGap))
		}
		cards = append(cards, renderTile(t, w, maxRows, hl))
	}
	out := lipgloss.JoinHorizontal(lipgloss.Top, cards...)
	if n := len(tiles) - len(shown); n > 0 {
		out += "\n" + dimStyle.Render(fmt.Sprintf("+%d more sources", n))
	}
	return out
}

func renderTile(t tile, w, maxRows int, hl hlFunc) string {
	inner := w - 4 // border and padding
	typ := t.Type
	if typ == "" {
		typ = t.Source
	}
	badge := lipgloss.NewStyle().Foreground(lipgloss.Color("#1a1a1a")).Background(sourceColor(t.Type)).
		Bold(true).Padding(0, 1).Render(strings.ToUpper(clip(typ, inner-2)))
	if t.Stale {
		badge += " " + staleStyle.Render("STALE")
	}
	lines := []string{badge}
	title := t.Source + " / " + t.Scope
	lines = append(lines, dimStyle.Render(clip(title, inner)), "")
	rows := t.Rows
	extra := 0
	if len(rows) > maxRows {
		extra = len(rows) - (maxRows - 1)
		rows = rows[:maxRows-1]
	}
	for _, r := range rows {
		mark := dimStyle.Render("·")
		if r.Won {
			mark = winStyle.Render("★")
		}
		if r.Field == labelsField {
			// a nested box: the border and padding take 4 of the tile's inner width
			box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#555555")).
				Padding(0, 1).Width(inner - 2).
				Render(strings.Join(wrapLabels(strings.Split(r.Value, ", "), inner-4, hl), "\n"))
			lines = append(lines, mark+" "+dimStyle.Render(labelsField), box)
			continue
		}
		label := strings.TrimPrefix(r.Field, t.Source+".")
		if utf8.RuneCountInString(label)+1+utf8.RuneCountInString(r.Value) <= inner-2 {
			lines = append(lines, mark+" "+dimStyle.Render(label)+" "+hl(r.Value, inner-2))
		} else {
			lines = append(lines, mark+" "+dimStyle.Render(clip(label, inner-2))+"\n  "+hl(r.Value, inner-2))
		}
	}
	if extra > 0 {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("+%d more fields", extra)))
	}
	border := sourceColor(t.Type)
	if t.Stale {
		border = "#6b6b6b"
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).
		Padding(0, 1).Width(w - 2).Render(strings.Join(lines, "\n"))
}

// hlFunc returns value clipped to room runes with the query's matches marked.
type hlFunc func(value string, room int) string

// wrapLabels lays labels out comma-separated over as many lines of at most
// room runes as needed, breaking only between labels.
func wrapLabels(labels []string, room int, hl hlFunc) []string {
	var lines []string
	cur, curW := "", 0
	for i, l := range labels {
		sep := ""
		if i < len(labels)-1 {
			sep = ","
		}
		piece := hl(l, room-len(sep)) + sep
		w := lipgloss.Width(piece)
		if cur != "" && curW+1+w > room {
			lines = append(lines, cur)
			cur, curW = "", 0
		}
		if cur != "" {
			cur, curW = cur+" ", curW+1
		}
		cur, curW = cur+piece, curW+w
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

// highlight returns s clipped to width runes (with a trailing "~" when cut),
// with the runes marked in marks drawn in hlStyle. Clipping happens before
// styling so an escape sequence is never cut.
func highlight(s string, marks []bool, width int) string {
	rs := []rune(s)
	cut := false
	if len(rs) > width {
		if width <= 0 {
			return ""
		}
		rs, marks, cut = rs[:width-1], marks[:width-1], true
	}
	var b strings.Builder
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && marks[j] == marks[i] {
			j++
		}
		if marks[i] {
			b.WriteString(hlStyle.Render(string(rs[i:j])))
		} else {
			b.WriteString(string(rs[i:j]))
		}
		i = j
	}
	if cut {
		b.WriteString("~")
	}
	return b.String()
}

func clip(s string, width int) string {
	if width < 1 {
		return ""
	}
	if utf8.RuneCountInString(s) <= width {
		return s
	}
	r := []rune(s)
	return string(r[:width-1]) + "~"
}

// queryWindow draws the query in room cells, scrolled so the caret cell (the
// character under the caret, or one blank past the end) is always inside it.
// The caret is a reverse-video cell while CaretOn.
func (m Model) queryWindow(room int) string {
	r := append([]rune(m.Query), ' ')
	if room < 1 {
		room = 1
	}
	start := 0
	if m.Caret >= room {
		start = m.Caret - room + 1
	}
	end := min(start+room, len(r))
	under := string(r[m.Caret])
	if m.CaretOn {
		under = lipgloss.NewStyle().Reverse(true).Render(under)
	}
	return string(r[start:m.Caret]) + under + string(r[m.Caret+1:end])
}
