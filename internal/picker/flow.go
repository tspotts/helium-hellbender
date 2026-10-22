package picker

import (
	"sort"
	"strings"

	"github.com/tspotts/helium-hellbender/internal/settings"
)

// sized is the tiles drawn at their own width and height, to be placed in
// columns that fit across cells.
type sized struct {
	boxes  [][]string
	widths []int
	across int
}

// placed is one tile drawn at its own size, x cells from the left and y lines
// from the top of the tiles' area.
type placed struct {
	x, y, w int
	box     []string
}

// renderColumns lays the tiles out in Tile columns of at most budget lines, or
// returns "" when not even one tile fits. Each tile is drawn at the width and
// height it needs, a tile taller than the budget cut to it. In TileFlowColumns
// tiles fill a column downward and then start the next, strictly in order; in
// TileFlowPackedColumns the columns are balanced to the shortest height that places every
// tile, and a later tile may drop into a gap under an earlier column. Tiles left
// out are summarised in a trailing Overflow line, for which a line is kept back
// whenever tiles would be left out and tileMinHeight is still left for tiles.
func renderColumns(tiles []tile, width, budget int, flow settings.TileFlow, hl hlFunc) string {
	if budget < tileMinHeight {
		return ""
	}
	ps, hidden := placeColumns(tiles, width, budget, flow, hl)
	if hidden > 0 && budget-1 >= tileMinHeight {
		ps, hidden = placeColumns(tiles, width, budget-1, flow, hl)
	} else {
		hidden = 0 // the Overflow line cannot be afforded
	}
	rows := 0
	for _, p := range ps {
		rows = max(rows, p.y+len(p.box))
	}
	out := make([]string, rows)
	for y := range out {
		var segs []placed
		for _, p := range ps {
			if p.y <= y && y < p.y+len(p.box) {
				segs = append(segs, p)
			}
		}
		sort.Slice(segs, func(i, j int) bool { return segs[i].x < segs[j].x })
		var b strings.Builder
		cur := 0
		for _, s := range segs {
			b.WriteString(strings.Repeat(" ", s.x-cur) + s.box[y-s.y])
			cur = s.x + s.w
		}
		out[y] = b.String()
	}
	if hidden > 0 {
		out = append(out, overflowLine(hidden))
	}
	return strings.Join(out, "\n")
}

// placeColumns draws every tile at its own size and places as many as fit in
// height lines, returning them with the count left out.
func placeColumns(tiles []tile, width, height int, flow settings.TileFlow, hl hlFunc) ([]placed, int) {
	s := sized{widths: make([]int, len(tiles)), boxes: make([][]string, len(tiles)), across: width}
	tallest := 0
	for i, t := range tiles {
		s.widths[i] = min(tileWidth(t), tileCap(width))
		body := tileBody(t, s.widths[i], height, hl)
		s.boxes[i] = strings.Split(tileBox(t, s.widths[i], body, len(body)+2), "\n")
		tallest = max(tallest, len(s.boxes[i]))
	}
	if flow != settings.TileFlowPackedColumns {
		return s.fill(height)
	}
	for h := tallest; h < height; h++ {
		if ps, hidden := s.backfill(h); hidden == 0 {
			return ps, 0
		}
	}
	return s.backfill(height)
}

// fill is the greedy flow: down a column until the next tile would pass
// height, then a new column to its right. When a tile does not fit across, it
// and every later tile are left out.
func (s sized) fill(height int) ([]placed, int) {
	var ps []placed
	x, y, colW := 0, 0, 0
	for i, box := range s.boxes {
		if y > 0 && y+len(box) > height {
			x += colW + tileGap
			y, colW = 0, 0
		}
		if x+s.widths[i] > s.across {
			return ps, len(s.boxes) - i
		}
		ps = append(ps, placed{x, y, s.widths[i], box})
		colW = max(colW, s.widths[i])
		y += len(box)
	}
	return ps, 0
}

// backfill places each tile, in order, in the first column of height
// lines with room for it and no narrower than the tile (the last column may
// widen if it still fits across), else in a new column to the right. A tile
// that fits nowhere is left out and later ones are still tried.
func (s sized) backfill(height int) ([]placed, int) {
	type column struct{ x, w, y int }
	var cols []column
	var ps []placed
	hidden := 0
tiles:
	for i, box := range s.boxes {
		w := s.widths[i]
		for c := range cols {
			last := c == len(cols)-1
			if cols[c].y+len(box) <= height && (w <= cols[c].w || (last && cols[c].x+w <= s.across)) {
				ps = append(ps, placed{cols[c].x, cols[c].y, w, box})
				cols[c].w = max(cols[c].w, w)
				cols[c].y += len(box)
				continue tiles
			}
		}
		x := 0
		if n := len(cols); n > 0 {
			x = cols[n-1].x + cols[n-1].w + tileGap
		}
		if x+w > s.across {
			hidden++
			continue
		}
		cols = append(cols, column{x, w, len(box)})
		ps = append(ps, placed{x, 0, w, box})
	}
	return ps, hidden
}
