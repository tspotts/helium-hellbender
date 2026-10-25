package picker

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// The Tile flows of the tview Picker's Host detail: where each Source tile
// goes, in the order the Host lists them (the merged Host has them in tile
// order). Strips fills Tile strips whose tiles share a height. Columns and
// packed-columns draw every tile at exactly the width and height its content
// needs, in Tile columns.

// placedTile is tile number i of the Host detail at its place: x cells from
// the left and y lines from the top of the pane, w by h cells.
type placedTile struct{ i, x, y, w, h int }

// tileFlowLayout is where the tiles go, and what is said about those left out.
type tileFlowLayout struct {
	placed   []placedTile
	hidden   int  // tiles left out
	overflow bool // the "+N more sources" Overflow line follows the tiles
	rows     int  // lines the tiles and the Overflow line take
}

// flowTiles places tiles in a pane of w cells and at most budget lines using
// flow. It places nothing, and says nothing, when not even one tile fits. A
// line is kept back for the Overflow line whenever tiles would be left out and
// paneTileMinHeight is still left for tiles.
func flowTiles(tiles []tile, w, budget int, flow settings.TileFlow) tileFlowLayout {
	if budget < paneTileMinHeight || w < paneTileSides+4 {
		return tileFlowLayout{}
	}
	widths := make([]int, len(tiles))
	needs := make([]int, len(tiles))
	for i, t := range tiles {
		widths[i] = min(paneTileWidth(t), tileCap(w))
		needs[i] = paneTileHeight(t, widths[i]-paneTileSides)
	}
	if flow == settings.TileFlowStrips {
		return flowStrips(widths, needs, w, budget)
	}
	packed := flow == settings.TileFlowPackedColumns
	placed, hidden := placeInColumns(widths, needs, w, budget, packed)
	l := tileFlowLayout{placed: placed, hidden: hidden}
	if hidden > 0 && budget-1 >= paneTileMinHeight {
		l.placed, l.hidden = placeInColumns(widths, needs, w, budget-1, packed)
	}
	for _, p := range l.placed {
		l.rows = max(l.rows, p.y+p.h)
	}
	l.overflow = l.hidden > 0 && l.rows < budget // a spare line is left for it
	if l.overflow {
		l.rows++
	}
	return l
}

// flowStrips is the strips flow: tiles that do not fit across continue in a
// further Tile strip below, in the same order, and the tiles in a strip share
// the height of its tallest. A strip gets the height its tallest tile needs and
// is drawn only if it fits at paneTileMinHeight in what remains; a strip never
// shrinks to make room for a later one. While tiles would be left out, one line
// is kept back for the Overflow line, unless even the first strip cannot spare
// it at paneTileMinHeight.
func flowStrips(widths, needs []int, w, budget int) tileFlowLayout {
	strips := packStrips(widths, w)
	var l tileFlowLayout
	remaining := budget
	drawn := 0
	for si, strip := range strips {
		avail := remaining
		if si < len(strips)-1 {
			avail-- // a later strip may not fit: keep a line for the Overflow line
		}
		if si == 0 && avail < paneTileMinHeight {
			avail = remaining // the Overflow line cannot be afforded
		}
		if avail < paneTileMinHeight {
			break
		}
		need := 0
		for _, i := range strip {
			need = max(need, needs[i])
		}
		h := min(need, avail)
		x := 0
		for _, i := range strip {
			l.placed = append(l.placed, placedTile{i: i, x: x, y: budget - remaining, w: widths[i], h: h})
			x += widths[i] + tileGap
		}
		remaining -= h
		drawn += len(strip)
	}
	l.hidden = len(widths) - drawn
	l.overflow = l.hidden > 0 && remaining >= 1
	l.rows = budget - remaining
	if l.overflow {
		l.rows++
	}
	return l
}

// placeInColumns places tiles of the given widths and needed heights in Tile
// columns of at most height lines, returning them with the count left out. A
// tile taller than height is cut to it. Unpacked, tiles fill a column downward
// and then start the next, strictly in order. Packed, the columns are balanced
// to the shortest height that places every tile, and a later tile may drop into
// a gap under an earlier column.
func placeInColumns(widths, needs []int, w, height int, packed bool) ([]placedTile, int) {
	heights := make([]int, len(needs))
	tallest := 0
	for i, n := range needs {
		heights[i] = min(n, height)
		tallest = max(tallest, heights[i])
	}
	if !packed {
		return fillColumns(widths, heights, w, height)
	}
	for h := tallest; h < height; h++ {
		if placed, hidden := backfillColumns(widths, heights, w, h); hidden == 0 {
			return placed, 0
		}
	}
	return backfillColumns(widths, heights, w, height)
}

// fillColumns is the greedy flow: down a column until the next tile would pass
// height, then a new column to its right. When a tile does not fit across, it
// and every later tile are left out.
func fillColumns(widths, heights []int, w, height int) ([]placedTile, int) {
	var placed []placedTile
	x, y, colW := 0, 0, 0
	for i := range widths {
		if y > 0 && y+heights[i] > height {
			x += colW + tileGap
			y, colW = 0, 0
		}
		if x+widths[i] > w {
			return placed, len(widths) - i
		}
		placed = append(placed, placedTile{i: i, x: x, y: y, w: widths[i], h: heights[i]})
		colW = max(colW, widths[i])
		y += heights[i]
	}
	return placed, 0
}

// backfillColumns places each tile, in order, in the first column of height
// lines with room for it and no narrower than the tile (the last column may
// widen if it still fits across), else in a new column to the right. A tile
// that fits nowhere is left out and later ones are still tried.
func backfillColumns(widths, heights []int, w, height int) ([]placedTile, int) {
	type column struct{ x, w, y int }
	var cols []column
	var placed []placedTile
	hidden := 0
tiles:
	for i := range widths {
		for c := range cols {
			last := c == len(cols)-1
			if cols[c].y+heights[i] <= height && (widths[i] <= cols[c].w || (last && cols[c].x+widths[i] <= w)) {
				placed = append(placed, placedTile{i: i, x: cols[c].x, y: cols[c].y, w: widths[i], h: heights[i]})
				cols[c].w = max(cols[c].w, widths[i])
				cols[c].y += heights[i]
				continue tiles
			}
		}
		x := 0
		if n := len(cols); n > 0 {
			x = cols[n-1].x + cols[n-1].w + tileGap
		}
		if x+widths[i] > w {
			hidden++
			continue
		}
		cols = append(cols, column{x, widths[i], heights[i]})
		placed = append(placed, placedTile{i: i, x: x, y: 0, w: widths[i], h: heights[i]})
	}
	return placed, hidden
}

// paneTileWidth is the width tile t needs to show everything on one line each:
// the widest of its Tile title (with the corners of the border), its rows and
// its nested blocks, plus border and padding.
func paneTileWidth(t tile) int {
	inner := 0
	keyW := keyWidth(t.Rows)
	for _, r := range t.Rows {
		if !r.Boxed {
			inner = max(inner, keyW+keyGap+ansi.StringWidth(r.Value))
			continue
		}
		inner = max(inner, ansi.StringWidth(r.Field))
		pairs := pairRows(r)
		pairKeyW := keyWidth(pairs)
		for _, p := range pairs {
			inner = max(inner, pairKeyW+keyGap+ansi.StringWidth(p.Value)+paneTileSides)
		}
	}
	return max(inner+paneTileSides, ansi.StringWidth(tileTitle(t))+2)
}
