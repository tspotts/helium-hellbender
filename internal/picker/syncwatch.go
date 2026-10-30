package picker

import (
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/tspotts/helium-hellbender/internal/model"
)

// Reloaded is what a Reload returns: everything the Picker takes from the
// Cache, so it can be swapped in as a whole.
type Reloaded struct {
	Search   SearchFunc
	Hint     HintFunc
	Complete CompleteFunc
	Footer   string
}

// SyncWatch lets the Picker show a Running Sync and pick up its result.
type SyncWatch struct {
	// Probe reports whether a Sync is running now.
	Probe func() bool
	// Spawned closes when the background Sync this run started has exited; nil
	// when this run started none.
	Spawned <-chan struct{}
	// Reload reads the Cache again.
	Reload func() (Reloaded, error)
}

// Reload swaps in r and keeps the Selection on its Host. The Query, the Caret
// and any open box are left as they are.
func (m *Model) Reload(r Reloaded) {
	var sel *model.Host
	if m.Cursor >= 0 && m.Cursor < len(m.Matches) {
		h := m.Matches[m.Cursor]
		sel = &h
	}
	m.search, m.hintOf, m.Footer = r.Search, r.Hint, r.Footer
	m.completeFn = r.Complete
	if m.complete.f != nil {
		m.complete.f = r.Complete
	}
	m.refresh()
	if m.complete.open { // the Host list shows the Preview while the box is open
		m.Matches = m.search(m.complete.preview)
		m.Cursor = min(m.Cursor, max(len(m.Matches)-1, 0))
	}
	if sel != nil {
		if i := findHost(m.Matches, *sel); i >= 0 {
			m.Cursor = i
		}
	}
}

// findHost is the index in hs of the Host that h became, or -1: the one with
// the same name, else one that a Source of h's still calls by the same name.
// A name can change under a Selection when an FQDN replaces one a Source
// derived itself, but what that Source calls the machine does not.
func findHost(hs []model.Host, h model.Host) int {
	for i, c := range hs {
		if c.Name == h.Name {
			return i
		}
	}
	for i, c := range hs {
		for _, a := range c.Sources {
			for _, b := range h.Sources {
				if a.Name != "" && a.Source == b.Source && a.Scope == b.Scope && a.Name == b.Name {
					return i
				}
			}
		}
	}
	return -1
}

// syncingNote follows the Footer's warning while a Sync is running.
const syncingNote = " (syncing)"

// footerLine is the Footer as drawn in width cells. The note keeps its place
// when the warning has to be clipped to make room for it.
func (m Model) footerLine(width int) string {
	if !m.Syncing || width <= cells(syncingNote) {
		return clip(m.Footer, width)
	}
	return clip(m.Footer, width-cells(syncingNote)) + syncingNote
}

// syncMsg asks the program to look for a Running Sync.
type syncMsg struct{}

const syncEvery = 2 * time.Second

func syncTick() tea.Cmd { return tea.Tick(syncEvery, func(time.Time) tea.Msg { return syncMsg{} }) }

// startSync takes the first look at the Sync, before the first frame.
func (p *program) startSync() {
	if p.m.Sync == nil {
		return
	}
	p.spawned = p.m.Sync.Spawned
	p.checkSync()
}

// checkSync looks for a Running Sync and reloads when one has ended. A Sync
// has ended when the lock was seen held and is free, or when the child this
// run spawned has exited without the lock ever being seen: it may have run
// between two looks. Until then a spawned child is taken to be running, since
// it may not have reached the lock yet.
func (p *program) checkSync() {
	w := p.m.Sync
	if w == nil {
		return
	}
	held := w.Probe()
	gone := false
	if p.spawned != nil {
		select {
		case <-p.spawned:
			gone = true
		default:
		}
	}
	switch {
	case held:
		p.seenHeld = true
		p.m.Syncing = true
	case p.seenHeld || gone:
		p.seenHeld, p.spawned, p.m.Syncing = false, nil, false
		if r, err := w.Reload(); err == nil {
			p.m.Reload(r)
		}
	default:
		p.m.Syncing = p.spawned != nil
	}
}
