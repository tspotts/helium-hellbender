package picker

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/tspotts/helium-hellbender/internal/search"
	"github.com/tspotts/helium-hellbender/internal/settings"
)

// layoutCacheMax bounds the cache: when it is full it is emptied, and the next
// frame refills it with what is on screen.
const layoutCacheMax = 64

// layoutCache remembers the Host detail lines View drew, so an animation tick
// that changes only the Phase does not measure and rebuild every tile.
//
// The key is every input of the layout: the tiles' own text (not the Host's
// identity, so a refreshed Host cannot be served stale), the width and budget,
// the Tile flow, the Query and the Highlight style. An entry whose lines carry
// a marked match is also tied to the Phase it was drawn at, because the match
// colour changes with it; one with no match in it holds at any Phase.
type layoutCache struct {
	mu     sync.Mutex
	lines  map[string]layoutEntry
	builds int // layouts built rather than served, for tests
}

type layoutEntry struct {
	lines   []string
	phased  bool // some line has a matched run, whose colour depends on phase
	phaseAt int  // the Phase it was drawn at, when phased
}

// detailLines returns the lines draw makes for tiles, from the cache when the
// same layout was drawn before. draw is given an hlFunc that reports through
// its second result whether it marked a match.
func (c *layoutCache) detailLines(key string, phase int, draw func(*bool) []string) []string {
	if c == nil {
		var marked bool
		return draw(&marked)
	}
	c.mu.Lock()
	e, ok := c.lines[key]
	c.mu.Unlock()
	if ok && (!e.phased || e.phaseAt == phase) {
		return e.lines
	}
	var marked bool
	lines := draw(&marked)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.builds++
	if c.lines == nil || len(c.lines) >= layoutCacheMax {
		c.lines = map[string]layoutEntry{}
	}
	c.lines[key] = layoutEntry{lines: lines, phased: marked, phaseAt: phase}
	return lines
}

// layoutKey is the cache key for the tiles drawn in width and budget.
func layoutKey(tiles []tile, width, budget int, flow settings.TileFlow, query string, hs settings.Highlight) string {
	var b strings.Builder
	num := func(n int) { b.WriteString(strconv.Itoa(n)); b.WriteByte(',') }
	str := func(s string) { num(len(s)); b.WriteString(s) } // length-prefixed: no value can run into the next
	num(width)
	num(budget)
	num(int(flow))
	num(int(hs))
	str(query)
	for _, t := range tiles {
		str(t.Source)
		str(t.Type)
		str(t.Scope)
		if t.Stale {
			b.WriteByte('s')
		}
		num(len(t.Rows))
		for _, r := range t.Rows {
			str(r.Field)
			str(r.Value)
			if r.Address {
				b.WriteByte('a')
			}
			if r.Boxed {
				b.WriteByte('b')
			}
			num(len(r.Pairs))
			for _, kv := range r.Pairs {
				str(kv[0])
				str(kv[1])
			}
		}
	}
	return b.String()
}

// noting wraps hl so that *marked is set once it draws a match.
func noting(q search.Query, hl func(search.Field, string, int, []bool) string, marked *bool) hlFunc {
	return func(f search.Field, value string, room int) string {
		marks := q.Highlight(value, f)
		if slices.Contains(marks, true) {
			*marked = true
		}
		return hl(f, value, room, marks)
	}
}
