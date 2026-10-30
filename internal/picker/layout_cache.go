package picker

import (
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"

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
// the Tile flow, the Query and the Highlight style. It leaves out the Phase,
// which only changes the colour of the matched runs. Each matched run is drawn
// into the layout as a placeholder of the same width, remembered as a runSlot,
// and drawn again at the current Phase on every use.
type layoutCache struct {
	mu     sync.Mutex
	lines  map[string]layoutEntry
	builds int // layouts built rather than served, for tests
}

// layoutEntry is one laid-out detail: lines holding a placeholder for each of
// slots. A layout that cannot use placeholders (see runRecorder.run) is kept
// as the lines drawn at one Phase, and used only at that Phase.
type layoutEntry struct {
	lines   []string
	slots   []runSlot
	phased  bool // lines are final, drawn at phaseAt, with no placeholders
	phaseAt int
}

// runSlot is a matched run of a value inside the layout: where its
// placeholder is and what draws it.
type runSlot struct {
	token string // the placeholder, width cells of one private-use rune
	value string
	marks []bool
	room  int
	width int // cells the run takes, at every Phase
}

// runDraw draws a run of value, clipped to room cells with marks coloured.
type runDraw func(value string, marks []bool, room int) string

// runRecorder is what a layout is drawn through: unmarked values are drawn as
// they are, matched ones as placeholders, which it records.
type runRecorder struct {
	slots  []runSlot
	plain  bool // draw every run as it is: placeholders are not usable
	opaque bool // a run could not be given a placeholder
}

// slotRuneBase is the first private-use rune used in placeholders, in plane 16,
// which no Host text uses.
const slotRuneBase = 0x100000

// isSlotRune reports whether r is a placeholder rune; one left in a filled
// layout means a placeholder was cut or split on its way into the lines.
func isSlotRune(r rune) bool { return r >= slotRuneBase }

// run draws value through draw, or as a placeholder when marks has a match in it.
func (r *runRecorder) run(value string, marks []bool, room int, draw runDraw) string {
	out := draw(value, marks, room)
	if !slices.Contains(marks, true) {
		return out // plain text: the same at every Phase
	}
	w := cells(out)
	token := strings.Repeat(string(rune(slotRuneBase+len(r.slots))), w)
	if r.plain || w == 0 || len(r.slots) >= 0xFFFD || ansi.StringWidth(token) != w {
		r.opaque = true
		return out
	}
	r.slots = append(r.slots, runSlot{token: token, value: value, marks: marks, room: room, width: w})
	return token
}

// fill returns lines with every placeholder drawn at the current Phase, or
// false when a run no longer takes the width its placeholder holds.
func fill(lines []string, slots []runSlot, draw runDraw) ([]string, bool) {
	if len(slots) == 0 {
		return lines, true
	}
	out := slices.Clone(lines)
	for _, s := range slots {
		fresh := draw(s.value, s.marks, s.room)
		if cells(fresh) != s.width {
			return nil, false
		}
		found := false
		for i, l := range out {
			if strings.Contains(l, s.token) {
				out[i] = strings.Replace(l, s.token, fresh, 1)
				found = true
				break
			}
		}
		if !found {
			return nil, false
		}
	}
	return out, true
}

// detailLines returns the lines laid out by build, from the cache when the same
// layout was built before. build draws through the recorder it is given; draw
// draws a matched run at the current Phase. The result may be the cache's own
// slice: callers must not modify it.
func (c *layoutCache) detailLines(key string, phase int, build func(*runRecorder) []string, draw runDraw) []string {
	if c == nil {
		return build(&runRecorder{plain: true})
	}
	c.mu.Lock()
	e, ok := c.lines[key]
	c.mu.Unlock()
	if ok {
		if e.phased {
			if e.phaseAt == phase {
				return e.lines
			}
		} else if lines, ok := fill(e.lines, e.slots, draw); ok {
			return lines
		}
	}
	rec := &runRecorder{}
	lines := build(rec)
	if !rec.opaque {
		// The height-measuring pass draws runs that never reach the lines.
		joined := strings.Join(lines, "\n")
		slots := slices.DeleteFunc(rec.slots, func(s runSlot) bool { return !strings.Contains(joined, s.token) })
		if filled, ok := fill(lines, slots, draw); ok && !strings.ContainsFunc(strings.Join(filled, "\n"), isSlotRune) {
			c.store(key, layoutEntry{lines: lines, slots: slots})
			return filled
		}
	}
	plain := build(&runRecorder{plain: true})
	c.store(key, layoutEntry{lines: plain, phased: true, phaseAt: phase})
	return plain
}

func (c *layoutCache) store(key string, e layoutEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.builds++
	if c.lines == nil || len(c.lines) >= layoutCacheMax {
		c.lines = map[string]layoutEntry{}
	}
	c.lines[key] = e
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
			num(len(r.Values))
			for _, v := range r.Values {
				str(v)
			}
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
