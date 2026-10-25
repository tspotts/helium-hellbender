package picker

import "sync"

// rowCache remembers the rowShape of Host list rows between frames, so a frame
// that differs from the last only in its Phase does not clip, measure and match
// every visible name again.
//
// A row's shape depends on three things only: the Host's name, the Query shown
// and the room the row is drawn in. The cache holds the shapes of one (Query,
// room) pair and drops them all the moment either changes, so it cannot return a
// shape computed for another Query or window width, and nothing has to
// invalidate it. A Host's name is the map key, so a renamed Host is a new key.
// The Selection and the animation step are not in the shape: the marker and the
// colour are added when a row is drawn. Between a Query or width change and the
// next, the cache holds at most one shape per Host name drawn since.
//
// Model is copied by value into View; the copies share one rowCache. A nil
// *rowCache is valid and caches nothing.
type rowCache struct {
	mu       sync.Mutex
	query    string
	room     int
	shapes   map[string]rowShape
	computed int // shapes built, for the test that the cache is used
}

// shape returns the shape of name under query in room cells, building it with
// build when this (query, room) has not seen it.
func (c *rowCache) shape(query string, room int, name string, build func() rowShape) rowShape {
	if c == nil {
		return build()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.shapes == nil || c.query != query || c.room != room {
		c.query, c.room, c.shapes = query, room, map[string]rowShape{}
	}
	s, ok := c.shapes[name]
	if !ok {
		s = build()
		c.shapes[name] = s
		c.computed++
	}
	return s
}
