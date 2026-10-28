package picker

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// Matched characters are drawn bold and underlined, which survives terminals
// and themes where colour does not.
var hlStyle = lipgloss.NewStyle().Bold(true).Underline(true)

var (
	dimStyle   = lipgloss.NewStyle().Faint(true)
	accent     = lipgloss.NewStyle().Foreground(lipgloss.Color("#C792EA")).Bold(true)
	staleStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("#FF6B6B")).Bold(true)
)

// sourceColors tints a Source's tile by its type; other types are grey.
var sourceColors = map[string]string{
	"gcp": "#4285F4", "chef": "#F18B21", "inventory": "#3FB950", "relbase": "#26C6DA",
}

func sourceColor(typ string) string {
	if c, ok := sourceColors[typ]; ok {
		return c
	}
	return "#888888"
}

const (
	tileGap = 1
	// hintGap is the blank cells between the query and its hint; queryMinRoom
	// the room the query keeps, below which the hint is left out.
	hintGap      = 2
	queryMinRoom = 20
	// tileCapFloor keeps the half-width cap from squeezing tiles to nothing in a
	// narrow pane. It is a limit on the cap, not a minimum tile width.
	tileCapFloor = 20
	// sideBySideMinWidth is the narrowest terminal LayoutAuto draws side by
	// side; narrower ones are drawn stacked.
	sideBySideMinWidth = 100
	// listPaneMinWidth is the narrowest the Host list pane gets, and listPaneGap
	// the cells between it and the Host detail pane (space, divider, space).
	listPaneMinWidth = 20
	listPaneGap      = 3
	listMinRows      = 3 // preferred Host list rows; given up last, and only down to the Selection
	// tileMinHeight is the smallest tile worth drawing: border, badge, blank
	// line and one line for the "+N more fields" Overflow line.
	tileMinHeight = 5
)

// tileRow is one value a Source reports.
type tileRow struct {
	Field, Value string
	Values       []string    // a row of several values: Value is them joined with ", "
	Address      bool        // the row is an address, its Field the address kind
	Pairs        [][2]string // a boxed row only: one key and value per line, in order
	Boxed        bool        // the row is a nested box headed by its Field, holding Pairs
}

// tile is everything one Source (Scope) says about a Host.
type tile struct {
	Source, Type, Scope string
	Stale               bool
	Rows                []tileRow
}

// labelsField is the Field of a GCP tile's one grouped row of Labels, whose
// Values are the Labels.
const labelsField = "labels"

// attributeGroups are the Attributes a Source type draws together in a nested
// box instead of one row each, by Source type: the box's heading and the keys it
// holds, in order. Each value of a key is a line of its own, drawn as an
// ordinary Attribute row inside the box.
var attributeGroups = map[string]struct {
	heading string
	keys    []string
}{
	"relbase": {"database", []string{"db", "keyrange", "tablet_type"}},
}

// sourceTiles returns one tile per Source of h: its addresses, then every
// Attribute its Observation carries that is not in an Attribute group, in
// alphabetical key order ignoring case, then at the bottom its nested boxes: the
// Labels and the Attribute group its type has. A name address that
// only repeats the Observation's own name (Relbase and inventory Observations
// carry one) is left out: it is the Observation's name, which the Host already
// carries as its name or an alias, not an address worth a row.
func sourceTiles(h model.Host) []tile {
	var out []tile
	for _, p := range h.Sources {
		t := tile{Source: p.Source, Type: p.SourceType, Scope: p.Scope, Stale: p.Stale}
		for _, a := range p.Addresses {
			if a.Kind == model.KindName && a.Value == p.Name {
				continue
			}
			t.Rows = append(t.Rows, tileRow{Field: a.Kind, Value: a.Value, Address: true})
		}
		if len(p.Rows) > 0 {
			t.Rows = append(t.Rows, storedRows(p.Rows)...)
			out = append(out, t)
			continue
		}
		attrs := p.Attributes
		g, hasGroup := attributeGroups[p.SourceType]
		inGroup := map[string]bool{}
		for _, k := range g.keys {
			inGroup[k] = true
		}
		keys := make([]string, 0, len(attrs))
		for k := range attrs {
			if !inGroup[k] {
				keys = append(keys, k)
			}
		}
		sort.Slice(keys, func(i, j int) bool {
			a, b := strings.ToLower(keys[i]), strings.ToLower(keys[j])
			return a < b || a == b && keys[i] < keys[j]
		})
		for _, k := range keys {
			t.Rows = append(t.Rows, tileRow{Field: k, Value: attrs[k].String()})
		}
		if len(p.Labels) > 0 {
			pairs := make([][2]string, len(p.Labels))
			for i, l := range p.Labels {
				pairs[i][0], pairs[i][1], _ = strings.Cut(l, "=")
			}
			t.Rows = append(t.Rows, tileRow{Field: labelsField, Pairs: pairs, Boxed: true})
		}
		if hasGroup {
			var pairs [][2]string
			for _, k := range g.keys {
				for _, val := range attrs[k] {
					pairs = append(pairs, [2]string{k, val})
				}
			}
			if len(pairs) > 0 {
				t.Rows = append(t.Rows, tileRow{Field: g.heading, Pairs: pairs, Boxed: true})
			}
		}
		out = append(out, t)
	}
	return out
}

// storedRows are the Tile rows of a Templated Observation's stored rows, in the
// order stored. A row with several values is one Tile row, its values joined
// with ", "; a row with none is left out. Rows sharing a Row group draw in one
// nested box placed where its first member sits, one line per value; a box
// with no lines is left out.
func storedRows(rows []model.Row) []tileRow {
	var out []tileRow
	boxAt := map[string]int{}
	for _, r := range rows {
		if len(r.Values) == 0 {
			continue
		}
		if r.Group == "" {
			tr := tileRow{Field: r.Label, Value: r.Values.String()}
			if len(r.Values) > 1 {
				tr.Values = r.Values
			}
			out = append(out, tr)
			continue
		}
		i, ok := boxAt[r.Group]
		if !ok {
			i = len(out)
			boxAt[r.Group] = i
			out = append(out, tileRow{Field: r.Group, Boxed: true})
		}
		for _, v := range r.Values {
			out[i].Pairs = append(out[i].Pairs, [2]string{r.Label, v})
		}
	}
	return out
}

// chrome is the part of the screen around the body for a terminal of the given
// size: the width (never under 20), the query lines above and the key hint
// lines below, and the room in lines the body gets.
func (m Model) chrome(width, height int) (w int, head, tail []string, room int) {
	if width < 20 {
		width = 20
	}
	if height < 1 {
		height = 1
	}
	head = []string{
		m.queryLine(width),
		dimStyle.Render(clip(fmt.Sprintf("  %d/%d", len(m.Matches), len(m.Matches))+m.previewNote(), width)),
	}
	hints := m.connectHint() + "  esc: cancel"
	if m.complete.f != nil {
		hints = m.completionHints()
	}
	if !m.complete.open {
		hints += "  " + m.helpHint()
	}
	tail = []string{dimStyle.Render(clip(hints, width))}
	if m.Footer != "" && height >= 4 {
		tail = append([]string{clip(m.Footer, width)}, tail...)
	}
	if height < 4 {
		head = head[:1]
	}
	if height < 3 {
		tail = nil
	}
	if box := m.completionBox(width, height); len(box) > 0 {
		head = append(append(head[:1:1], box...), head[1:]...)
	}
	return width, head, tail, height - len(head) - len(tail)
}

// queryLine is the prompt and the query, then the hint when it fits beside a
// query of at least queryMinRoom cells.
func (m Model) queryLine(width int) string {
	prompt := accent.Render("❯ ")
	if hw := ansi.StringWidth(m.hint); hw > 0 && width-2-hintGap-hw >= queryMinRoom {
		return prompt + m.queryWindow(width-2-hintGap-hw) + strings.Repeat(" ", hintGap) + dimStyle.Render(m.hint)
	}
	return prompt + m.queryWindow(width-2)
}

// sideBySideAt reports whether a terminal of this width is drawn side by side.
func (m Model) sideBySideAt(width int) bool {
	return m.Options.Layout == settings.LayoutSideBySide || (m.Options.Layout == settings.LayoutAuto && width >= sideBySideMinWidth)
}

// fieldIn returns the func that draws one row's text in w cells: prefix plus
// value with the query's matches in value marked, clipped to w as a whole.
func (m Model) fieldIn(q search.Query, w int) func(prefix, value string) string {
	return func(prefix, value string) string {
		room := max(w-cells(prefix), 0)
		shape := m.rowCache.shape(m.shownQuery(), room, value, func() rowShape {
			return shapeRow(value, q.Highlight(value, search.NameField), room)
		})
		return prefix + shape.draw(m.Options.Highlight, m.Phase)
	}
}

// stackedBody is the Host detail and the Host list lines in the stacked Layout
// in room body lines. The list keeps its preferred rows (at least the
// Selection) and the detail gets what is left.
func (m Model) stackedBody(q search.Query, width, room int) (detail []string, listRows int) {
	listPref := min(len(m.Matches), listMinRows)
	if h, ok := m.Selected(); ok && room-1-listPref >= 1 {
		detail = m.detail(h, width, room-1-listPref, q)
	}
	listRows = room
	if len(detail) > 0 {
		listRows = room - 1 - len(detail)
	}
	return detail, m.visibleRows(listRows)
}

// HostListRows is how many Host list rows View draws for the current Selection
// in a terminal of the given size, in either Layout.
func (m Model) HostListRows(width, height int) int {
	width, _, _, room := m.chrome(width, height)
	if !m.sideBySideAt(width) {
		_, room = m.stackedBody(search.Parse(m.shownQuery()), width, room)
	}
	return m.visibleRows(room)
}

// visibleRows is how many Host list rows get drawn in room lines.
func (m Model) visibleRows(room int) int {
	return max(min(room, len(m.Matches)), 0)
}

// View renders the picker for a terminal of the given size, using "\n" line
// breaks: the Query line, one line per Host, the Selection's Host detail (one
// Source tile per Source, laid out in the Model's Options.TileFlow; the
// Selection row in the Host list is the Host's only caption) and the footer.
// It never returns more than height lines. The top line and the Selection
// stay; space is given up in this order: tile rows, tiles, the Host detail,
// Host list rows down to the Selection, then below 4 lines the Match count,
// then the Key hints.
func (m Model) View(width, height int) string {
	screen := m.screen(width, height)
	if m.theme != nil {
		return m.themeOverlay(screen, width, height)
	}
	if m.HelpOpen {
		return helpOverlay(screen, width, height)
	}
	return screen
}

// screen is the Picker's own lines, without the Help box.
func (m Model) screen(width, height int) string {
	width, head, tail, room := m.chrome(width, height)
	q := search.Parse(m.shownQuery())
	if m.sideBySideAt(width) {
		return m.sideBySide(q, width, room, head, tail)
	}
	field := m.fieldIn(q, width)
	detail, listRows := m.stackedBody(q, width, room)

	body := m.hostRows(field, width, listRows)
	if len(detail) > 0 || len(body) < room {
		body = append(body, "")
	}
	body = append(body, detail...)
	// Backstop: a line that wrapped must not push the top of the screen off.
	if len(body) > room {
		body = body[:max(room, 0)]
	}

	var b strings.Builder
	for _, l := range head {
		b.WriteString(l + "\n")
	}
	for _, l := range body {
		b.WriteString(l + "\n")
	}
	for _, l := range tail {
		b.WriteString(l + "\n")
	}
	return b.String()
}

// hostRows is the Host list rows that fit in rows lines, scrolled so the
// Selection is the last row once it would fall below them. field draws one
// row's text in width cells, and the Selection's row is drawn in the
// Model's Options.SelectionStyle.
func (m Model) hostRows(field func(prefix, value string) string, width, rows int) []string {
	var out []string
	start := 0
	if m.Cursor >= rows {
		start = m.Cursor - rows + 1
	}
	for i := start; i < len(m.Matches) && i < start+rows; i++ {
		out = append(out, m.hostRow(field, width, i))
	}
	return out
}

// sideBySide draws the side-by-side Layout in room body lines: the Host list
// on the left, sized to the longest Host name (but at most about 40% of the
// width), and the Host detail in the pane to its right. The list gets the full
// height.
func (m Model) sideBySide(q search.Query, width, room int, head, tail []string) string {
	longest := 0
	for _, h := range m.Matches {
		longest = max(longest, cells(h.Name))
	}
	listW := min(max(longest+2, listPaneMinWidth), width*2/5)
	paneW := width - listW - listPaneGap
	list := m.hostRows(m.fieldIn(q, listW), listW, m.visibleRows(room))
	var detail []string
	if h, ok := m.Selected(); ok {
		detail = m.detail(h, paneW, room, q)
	}
	rows := min(max(len(list), len(detail)), room)
	divider := " " + dimStyle.Render("│") + " "

	// An animated frame is tens of KB of colour sequences; sizing the builder
	// once saves the repeated growth and the garbage it leaves every frame.
	size := rows * (len(divider) + listW + 1)
	for _, ls := range [][]string{head, tail, list[:min(len(list), rows)], detail[:min(len(detail), rows)]} {
		for _, l := range ls {
			size += len(l) + 1
		}
	}
	var b strings.Builder
	b.Grow(size)
	for _, l := range head {
		b.WriteString(l + "\n")
	}
	for i := 0; i < rows; i++ {
		left, right := "", ""
		if i < len(list) {
			left = list[i]
		}
		if i < len(detail) {
			right = detail[i]
			if cells(right) > paneW {
				right = ansi.Truncate(right, paneW, "") // a narrow pane can be narrower than a line
			}
		}
		b.WriteString(left + strings.Repeat(" ", max(listW-cells(left), 0)) + divider + right + "\n")
	}
	for _, l := range tail {
		b.WriteString(l + "\n")
	}
	return b.String()
}

// detail is the Host detail for h, as at most budget lines: its Source tiles
// with their Overflow line, the "no sources" line, or nothing when not even one
// tile fits. It has no caption of its own; the Selection row names the Host.
func (m Model) detail(h model.Host, width, budget int, q search.Query) []string {
	tiles := sourceTiles(h)
	key := layoutKey(tiles, width, budget, m.Options.TileFlow, m.Query, m.Options.Highlight)
	draw := m.highlight
	return m.layouts.detailLines(key, m.Phase, func(rec *runRecorder) []string {
		hl := func(f search.Field, value string, room int) string {
			return rec.run(value, q.Highlight(value, f), room, draw)
		}
		t := renderTiles(tiles, width, budget, m.Options.TileFlow, hl)
		if t == "" {
			return nil
		}
		return strings.Split(t, "\n")
	}, draw)
}

// renderTiles lays the tiles out in at most budget lines using the given Tile
// flow, or returns "" when not even one tile fits. Each tile is as wide as its
// content needs, up to a cap. TileFlowStrips fills Tile strips whose tiles share
// a height; the other flows draw each tile at its own size in Tile columns.
// Tiles left out are summarised in a trailing Overflow line.
func renderTiles(tiles []tile, width, budget int, flow settings.TileFlow, hl hlFunc) string {
	if len(tiles) == 0 {
		if budget < 1 {
			return ""
		}
		return dimStyle.Render("no sources")
	}
	if flow != settings.TileFlowStrips {
		return renderColumns(tiles, width, budget, flow, hl)
	}
	return renderStrips(tiles, width, budget, hl)
}

// renderStrips is the strips flow: tiles that do not fit across continue in a
// further Tile strip below, in the same order, and the tiles in a strip share
// the height of its tallest.
func renderStrips(tiles []tile, width, budget int, hl hlFunc) string {
	widths := make([]int, len(tiles))
	for i, t := range tiles {
		widths[i] = min(tileWidth(t), tileCap(width))
	}
	strips := packStrips(widths, width)
	heights := stripHeights(tiles, widths, strips, budget)
	if len(heights) == 0 {
		return ""
	}
	drawn := 0
	var out []string
	for si, h := range heights {
		cards := make([]string, 0, 2*len(strips[si]))
		for k, i := range strips[si] {
			if k > 0 {
				cards = append(cards, strings.Repeat(" ", tileGap))
			}
			cards = append(cards, tileBox(tiles[i], widths[i], tileBody(tiles[i], widths[i], h, hl), h))
		}
		out = append(out, lipgloss.JoinHorizontal(lipgloss.Top, cards...))
		drawn += len(strips[si])
	}
	if hidden := len(tiles) - drawn; hidden > 0 && budget-sum(heights) >= 1 {
		out = append(out, overflowLine(hidden))
	}
	return strings.Join(out, "\n")
}

// overflowLine is the dim "+N more sources" line under the tiles.
func overflowLine(hidden int) string {
	return dimStyle.Render(fmt.Sprintf("+%d more sources", hidden))
}

func sum(xs []int) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return n
}

// packStrips splits tile indexes, in order, into strips that each fit width.
func packStrips(widths []int, width int) [][]int {
	var strips [][]int
	used := 0
	for i, w := range widths {
		if len(strips) == 0 || used+tileGap+w > width {
			strips = append(strips, nil)
			used = -tileGap
		}
		strips[len(strips)-1] = append(strips[len(strips)-1], i)
		used += tileGap + w
	}
	return strips
}

// stripHeights is the height of each strip that gets drawn, in order. A strip
// gets the height its tallest tile needs, and a strip is drawn only if it fits
// at tileMinHeight in what remains; a strip never shrinks to make room for a
// later one. While tiles would be left out, one line is kept back for the
// "+N more sources" Overflow line, unless even the first strip cannot spare it
// at tileMinHeight.
func stripHeights(tiles []tile, widths []int, strips [][]int, budget int) []int {
	var heights []int
	remaining := budget
	for si, strip := range strips {
		avail := remaining
		if si < len(strips)-1 {
			avail-- // a later strip may not fit: keep a line for the Overflow line
		}
		if si == 0 && avail < tileMinHeight {
			avail = remaining // the Overflow line cannot be afforded
		}
		if avail < tileMinHeight {
			break
		}
		need := 0
		for _, i := range strip {
			need = max(need, tileHeight(tiles[i], widths[i]))
		}
		h := min(need, avail)
		heights = append(heights, h)
		remaining -= h
	}
	return heights
}

// tileCap is the widest a tile may be: about half the width, but never so
// narrow that a tile is unreadable.
func tileCap(width int) int {
	return min(width, max((width-tileGap)/2, tileCapFloor))
}

// typeName is what a tile's Tile badge says.
func typeName(t tile) string {
	if t.Type == "" {
		return t.Source
	}
	return t.Type
}

// Cells a tile and its parts spend on decoration around their text.
const (
	tileChrome     = 4 // border and padding of a tile
	badgeChrome    = 2 // padding of a Tile badge
	rowIndent      = 2 // indent of a value moved to the line under its field name
	labelBoxChrome = 4 // border and padding of a nested box: the Labels group or an Attribute group
)

// tileWidth is the width tile t needs to show all its content on one line
// each: the widest of its badge (with STALE), rows and nested boxes,
// plus border and padding.
func tileWidth(t tile) int {
	inner := ansi.StringWidth(strings.ToUpper(typeName(t))) + badgeChrome
	if t.Stale {
		inner += 1 + ansi.StringWidth("STALE")
	}
	for _, r := range t.Rows {
		if r.Boxed {
			inner = max(inner, ansi.StringWidth(r.Field))
			for _, kv := range r.Pairs {
				inner = max(inner, ansi.StringWidth(kv[0])+1+ansi.StringWidth(kv[1])+labelBoxChrome)
			}
			continue
		}
		inner = max(inner, ansi.StringWidth(r.Field)+1+ansi.StringWidth(r.Value))
	}
	return inner + tileChrome
}

// tileHeight is the lines tile t takes at width w with no height limit. It
// counts lines without drawing any, so it takes no Highlight.
func tileHeight(t tile, w int) int {
	return tileHeadLines + sum(rowHeights(t, w-tileChrome)) + borderLines
}

const (
	tileHeadLines = 2 // the Tile badge and a blank line at the top of a tile's body
	borderLines   = 2 // top and bottom border of a tile or nested box
)

// rowHeights is the lines each row of tile t takes in a tile of inner width.
func rowHeights(t tile, inner int) []int {
	hs := make([]int, len(t.Rows))
	for i, r := range t.Rows {
		hs[i] = rowHeight(r, inner)
	}
	return hs
}

// rowHeight is len(rowLines(t, r, inner, hl)) for every hl, without drawing.
func rowHeight(r tileRow, inner int) int {
	if r.Boxed {
		n := 0
		for _, kv := range r.Pairs {
			n += rowHeight(tileRow{Field: kv[0], Value: kv[1]}, inner-labelBoxChrome)
		}
		return 1 + max(n, 1) + borderLines // the box's heading, its lines (one blank when empty) and its border
	}
	if ansi.StringWidth(r.Field)+1+ansi.StringWidth(r.Value) <= inner {
		return 1
	}
	return 2
}

// tileBody is the lines inside tile t's border at width w: the badge, a blank
// line and as many rows as fit in budget lines (border included), ending in an
// Overflow line when rows are left out.
func tileBody(t tile, w, budget int, hl hlFunc) []string {
	inner := w - tileChrome
	badge := lipgloss.NewStyle().Foreground(lipgloss.Color("#1a1a1a")).Background(lipgloss.Color(sourceColor(t.Type))).
		Bold(true).Padding(0, 1).Render(strings.ToUpper(clip(typeName(t), inner-badgeChrome)))
	if t.Stale {
		badge += " " + staleStyle.Render("STALE")
	}
	lines := []string{badge, ""} // tileHeadLines of them

	heights := rowHeights(t, inner)
	total := sum(heights)
	body := budget - borderLines - len(lines) // lines left for rows under the border, Tile badge and blank line
	shown, used := len(heights), total
	if total > body {
		shown, used = 0, 0
		for shown < len(heights) && used+heights[shown] <= body-1 {
			used += heights[shown]
			shown++
		}
	}
	for _, r := range t.Rows[:shown] {
		lines = append(lines, rowLines(t, r, inner, hl)...)
	}
	if extra := len(heights) - shown; extra > 0 {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("+%d more fields", extra)))
	}
	return lines
}

// tileBox draws lines in tile t's border, padded with blank lines to height
// lines so tiles in one strip share a height.
func tileBox(t tile, w int, lines []string, height int) string {
	border := sourceColor(t.Type)
	if t.Stale {
		border = "#6b6b6b"
	}
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color(border)).
		Padding(0, 1).Width(w).Height(height).Render(strings.Join(lines, "\n"))
}

// rowLines is the lines one row of tile t takes, in a tile of inner width.
func rowLines(t tile, r tileRow, inner int, hl hlFunc) []string {
	if r.Boxed {
		// a nested box: the border and padding take 4 of the tile's inner width
		var lines []string
		for _, kv := range r.Pairs {
			lines = append(lines, rowLines(t, tileRow{Field: kv[0], Value: kv[1]}, inner-4, hl)...)
		}
		box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("#555555")).
			Padding(0, 1).Width(inner).
			Render(strings.Join(lines, "\n"))
		return append([]string{dimStyle.Render(r.Field)}, strings.Split(box, "\n")...)
	}
	label := r.Field
	f := search.RowField(r.Field, r.Values)
	if r.Address {
		f = search.AddrField
	}
	if ansi.StringWidth(label)+1+ansi.StringWidth(r.Value) <= inner {
		return []string{dimStyle.Render(label) + " " + hl(f, r.Value, inner)}
	}
	return []string{dimStyle.Render(clip(label, inner)), strings.Repeat(" ", rowIndent) + hl(f, r.Value, inner-rowIndent)}
}

// hlFunc returns value, a value of the Host field f, clipped to room cells with
// the query's matches marked.
type hlFunc func(f search.Field, value string, room int) string

// runeCells is the terminal cells r takes: 2 for CJK and emoji, 0 for
// combining marks, otherwise 1.
func runeCells(r rune) int {
	if fastRune(r) {
		return 1
	}
	return ansi.StringWidth(string(r))
}

// fitRunes is how many leading runes of rs fit in room cells. A double-width
// rune that does not fit in the remaining room is left out whole.
func fitRunes(rs []rune, room int) int {
	used := 0
	for i, r := range rs {
		if used += runeCells(r); used > room {
			return i
		}
	}
	return len(rs)
}

// highlight returns s clipped to width cells (with a trailing "~" when cut),
// with the runes marked in marks drawn in style hs at animation step phase.
// Clipping happens before styling so an escape sequence is never cut, and
// never splits a double-width character.
func highlight(s string, marks []bool, width int, hs settings.Highlight, phase int) string {
	rs, marks, cut, ok := clipRunes(s, marks, width)
	if !ok {
		return ""
	}
	return drawRuns(rs, marks, cut, hs, phase)
}

// drawRuns draws rs, already clipped, with the runes marked in marks in style
// hs at animation step phase, then the "~" that says the text was cut.
func drawRuns(rs []rune, marks []bool, cut bool, hs settings.Highlight, phase int) string {
	if hs == settings.HighlightCursor || hs == settings.HighlightSpinline {
		render := renderCursor
		if hs == settings.HighlightSpinline {
			render = renderSpinline
		}
		out := render(rs, marks, phase)
		if cut {
			out += "~"
		}
		return out
	}
	var b strings.Builder
	for i := 0; i < len(rs); {
		j := i
		for j < len(rs) && marks[j] == marks[i] {
			j++
		}
		if marks[i] {
			b.WriteString(renderHighlight(hs, string(rs[i:j]), i, phase))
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

// clipRunes returns the runes of s that fit width cells, with room for a
// trailing "~" when cut, and their marks. ok is false when width has no room.
func clipRunes(s string, marks []bool, width int) (rs []rune, ms []bool, cut, ok bool) {
	rs = []rune(s)
	if cells(s) <= width {
		return rs, marks, false, true
	}
	if width <= 0 {
		return nil, nil, false, false
	}
	n := fitRunes(rs, width-1)
	return rs[:n], marks[:n], true, true
}

func (m Model) highlight(s string, marks []bool, width int) string {
	return highlight(s, marks, width, m.Options.Highlight, m.Phase)
}

// rowShape is a Host list row's name once clipped to its room, with the runes
// the query marks: everything about the row that does not change with the
// animation step.
type rowShape struct {
	rs    []rune
	marks []bool
	cut   bool
	free  int // cells the name leaves free in its room, where shuriken draws past the text
	ok    bool
}

// shapeRow clips s to width cells and carries its marks along.
func shapeRow(s string, marks []bool, width int) rowShape {
	rs, marks, cut, ok := clipRunes(s, marks, width)
	return rowShape{rs: rs, marks: marks, cut: cut, free: width - cells(s), ok: ok}
}

// draw is the row in style hs at animation step phase. The one style that
// draws past the end of its text, shuriken, uses the cells the name leaves
// free; every other style is drawn as drawRuns draws it.
func (r rowShape) draw(hs settings.Highlight, phase int) string {
	if !r.ok {
		return ""
	}
	if hs != settings.HighlightShuriken {
		return drawRuns(r.rs, r.marks, r.cut, hs, phase)
	}
	if r.cut {
		return renderShuriken(r.rs, r.marks, 0, phase) + "~"
	}
	return renderShuriken(r.rs, r.marks, r.free, phase)
}

// clip returns s in at most width cells, ending in "~" when cut.
func clip(s string, width int) string {
	if width < 1 {
		return ""
	}
	if cells(s) <= width {
		return s
	}
	r := []rune(s)
	return string(r[:fitRunes(r, width-1)]) + "~"
}

// queryWindow draws the query in room cells, scrolled so the caret cell (the
// character under the caret, or one blank past the end) is always inside it.
// The caret is a reverse-video cell while CaretOn.
func (m Model) queryWindow(room int) string {
	m.clampCaret()
	r := append([]rune(m.Query), ' ')
	if room < 1 {
		room = 1
	}
	// Scroll left only as far as the caret cell needs, then fill the right.
	start := m.Caret
	used := runeCells(r[m.Caret])
	for start > 0 && used+runeCells(r[start-1]) <= room {
		start--
		used += runeCells(r[start])
	}
	end := m.Caret + 1
	for end < len(r) && used+runeCells(r[end]) <= room {
		used += runeCells(r[end])
		end++
	}
	under := string(r[m.Caret])
	if m.CaretOn {
		under = lipgloss.NewStyle().Reverse(true).Render(under)
	}
	return string(r[start:m.Caret]) + under + string(r[m.Caret+1:end])
}
