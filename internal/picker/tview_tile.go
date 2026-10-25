package picker

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/tspotts/helium-hellbender/internal/search"
)

// The Host detail of the tview Picker: one bordered Source tile per Observation
// of the Selection, stacked down the pane. Tile flows are a later ticket; the
// content of a tile is final.

const (
	paneTileSides = 4 // border and padding of a tile or nested block, both sides
	// paneTileMinHeight is the smallest tile worth drawing: border, one row and
	// the "+N more fields" Overflow line.
	paneTileMinHeight = 4
	keyGap            = 2 // cells between a key and its value
)

// nestedBorder is the grey of a nested block's border.
const nestedBorder = "#555555"

// detailPane draws the Host detail: the tiles, then an Overflow line if some do
// not fit, or the "no sources" line. It is only touched on the application's
// event goroutine.
type detailPane struct {
	*tview.Box
	tiles []tile
	hl    tviewHL
}

// tviewHL returns value, a value of the Host field f, clipped to room cells and
// escaped for tview, with the Query's matches marked.
type tviewHL func(f search.Field, value string, room int) string

func plainHL(_ search.Field, value string, room int) string {
	return tview.Escape(clip(value, room))
}

func newDetailPane() *detailPane {
	return &detailPane{Box: tview.NewBox(), hl: plainHL}
}

func (d *detailPane) Draw(screen tcell.Screen) {
	d.Box.DrawForSubclass(screen, d)
	x, y, w, h := d.GetInnerRect()
	if len(d.tiles) == 0 {
		tview.Print(screen, "[gray] no sources", x, y, w, tview.AlignLeft, tcell.ColorDefault)
		return
	}
	heights := paneTileHeights(d.tiles, w, h)
	for i, th := range heights {
		d.drawTile(screen, d.tiles[i], x, y, w, th)
		y += th
	}
	if hidden := len(d.tiles) - len(heights); hidden > 0 && h-sumInts(heights) >= 1 {
		tview.Print(screen, fmt.Sprintf("[gray]+%d more sources", hidden), x, y, w, tview.AlignLeft, tcell.ColorDefault)
	}
}

// paneTileHeights is the height of each tile that gets drawn, in order. A tile gets
// the height its content needs and is drawn only if it fits at paneTileMinHeight in
// what remains; a tile never shrinks to make room for a later one. While tiles
// would be left out, one line is kept back for the "+N more sources" Overflow
// line, unless even the first tile cannot spare it at paneTileMinHeight.
func paneTileHeights(tiles []tile, w, budget int) []int {
	var heights []int
	remaining := budget
	for i, t := range tiles {
		avail := remaining
		if i < len(tiles)-1 {
			avail-- // a later tile may not fit: keep a line for the Overflow line
		}
		if i == 0 && avail < paneTileMinHeight {
			avail = remaining // the Overflow line cannot be afforded
		}
		if avail < paneTileMinHeight {
			break
		}
		h := min(paneTileHeight(t, w-paneTileSides), avail)
		heights = append(heights, h)
		remaining -= h
	}
	return heights
}

func sumInts(xs []int) int {
	n := 0
	for _, x := range xs {
		n += x
	}
	return n
}

// paneTileHeight is the lines tile t takes with inner cells of width and no height
// limit: its rows and the border.
func paneTileHeight(t tile, inner int) int {
	return sumInts(paneRowHeights(t.Rows, inner)) + 2
}

// drawTile draws t in a box of w by h cells at x, y. Its Tile title is set into
// the top border: Source and Scope, tinted by the Source's type, and a STALE
// mark with a grey border when the Scope is Stale.
func (d *detailPane) drawTile(screen tcell.Screen, t tile, x, y, w, h int) {
	tint := tcell.GetColor(sourceColor(t.Type))
	title := fmt.Sprintf(" %s · %s ", tview.Escape(t.Source), tview.Escape(t.Scope))
	border := tint
	if t.Stale {
		title += "[#FF6B6B::b]STALE[-:-:-] "
		border = staleGrey
	}
	box := tview.NewBox().SetBorder(true).SetBorderPadding(0, 0, 1, 1).
		SetBorderColor(border).SetTitle(title).SetTitleColor(tint)
	box.SetRect(x, y, w, h)
	box.Draw(screen)

	ix, iy, iw, ih := box.GetInnerRect()
	for i, l := range d.tileLines(t, iw, ih) {
		tview.Print(screen, l, ix, iy+i, iw, tview.AlignLeft, tcell.ColorDefault)
	}
}

// tileLines is the lines inside tile t's border, as many rows as fit in budget
// lines, ending in an Overflow line when rows are left out.
func (d *detailPane) tileLines(t tile, inner, budget int) []string {
	heights := paneRowHeights(t.Rows, inner)
	shown, used := len(heights), sumInts(heights)
	if used > budget {
		shown, used = 0, 0
		for shown < len(heights) && used+heights[shown] <= budget-1 {
			used += heights[shown]
			shown++
		}
	}
	keyW := keyWidth(t.Rows)
	var lines []string
	for _, r := range t.Rows[:shown] {
		for _, l := range d.rowLines(r, keyW, inner) {
			lines = append(lines, l.text)
		}
	}
	if extra := len(heights) - shown; extra > 0 {
		lines = append(lines, fmt.Sprintf("[gray]+%d more fields", extra))
	}
	return lines
}

// keyWidth is the cells of the widest key among the ordinary rows, which the
// values of those rows line up after.
func keyWidth(rows []tileRow) int {
	w := 0
	for _, r := range rows {
		if !r.Boxed {
			w = max(w, ansi.StringWidth(r.Field))
		}
	}
	return w
}

// paneRowHeights is the lines each row takes in a tile of inner cells of width.
func paneRowHeights(rows []tileRow, inner int) []int {
	keyW := keyWidth(rows)
	hs := make([]int, len(rows))
	for i, r := range rows {
		hs[i] = paneRowHeight(r, keyW, inner)
	}
	return hs
}

// paneRowHeight is len(rowLines(r, keyW, inner)) without drawing.
func paneRowHeight(r tileRow, keyW, inner int) int {
	if r.Boxed {
		pairs := pairRows(r)
		n := 0
		for _, p := range pairs {
			n += paneRowHeight(p, keyWidth(pairs), inner-paneTileSides)
		}
		return 1 + max(n, 1) + 2 // the heading, the lines (one blank when empty) and the border
	}
	if keyW+keyGap+ansi.StringWidth(r.Value) <= inner {
		return 1
	}
	return 2
}

// pairRows are the lines of a nested block as ordinary rows.
func pairRows(r tileRow) []tileRow {
	rows := make([]tileRow, len(r.Pairs))
	for i, kv := range r.Pairs {
		rows[i] = tileRow{Field: kv[0], Value: kv[1]}
	}
	return rows
}

// styledLine is a line of tagged text and the cells it takes once drawn.
type styledLine struct {
	text  string
	cells int
}

// rowLines is the lines one row takes in a tile of inner cells of width: the
// dim key, then the value, on one line if they fit and else the value indented
// on the line under the key. A nested block is its heading and a bordered box
// of its lines.
func (d *detailPane) rowLines(r tileRow, keyW, inner int) []styledLine {
	if r.Boxed {
		return d.blockLines(r, inner)
	}
	f := search.AttributeField(r.Field)
	if r.Address {
		f = search.AddrField
	}
	key := clip(r.Field, inner)
	if keyW+keyGap+ansi.StringWidth(r.Value) <= inner {
		pad := keyW - ansi.StringWidth(key)
		cells := keyW + keyGap + ansi.StringWidth(r.Value)
		return []styledLine{{"[gray]" + tview.Escape(key) + "[-]" + strings.Repeat(" ", pad+keyGap) + d.hl(f, r.Value, inner-keyW-keyGap), cells}}
	}
	room := inner - keyGap
	return []styledLine{
		{"[gray]" + tview.Escape(key) + "[-]", ansi.StringWidth(key)},
		{strings.Repeat(" ", keyGap) + d.hl(f, r.Value, room), keyGap + min(ansi.StringWidth(r.Value), room)},
	}
}

// blockLines is a nested block: its heading, then its lines in a grey rounded
// border, each drawn as an ordinary row.
func (d *detailPane) blockLines(r tileRow, inner int) []styledLine {
	pairs := pairRows(r)
	keyW := keyWidth(pairs)
	edge := "[" + nestedBorder + "]"
	bar := edge + "│[-]"
	room := inner - paneTileSides
	lines := []styledLine{
		{"[gray]" + tview.Escape(r.Field) + "[-]", ansi.StringWidth(r.Field)},
		{edge + "╭" + strings.Repeat("─", inner-2) + "╮[-]", inner},
	}
	var body []styledLine
	for _, p := range pairs {
		body = append(body, d.rowLines(p, keyW, room)...)
	}
	if len(body) == 0 {
		body = []styledLine{{}}
	}
	for _, l := range body {
		lines = append(lines, styledLine{bar + " " + l.text + strings.Repeat(" ", room-l.cells) + " " + bar, inner})
	}
	return append(lines, styledLine{edge + "╰" + strings.Repeat("─", inner-2) + "╯[-]", inner})
}
