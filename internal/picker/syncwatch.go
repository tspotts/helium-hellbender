package picker

import (
	"time"

	tea "charm.land/bubbletea/v2"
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

// Reload swaps in r and keeps the Selection on its Host.
func (m *Model) Reload(r Reloaded) {}

// syncMsg asks the program to look for a Running Sync.
type syncMsg struct{}

const syncEvery = 2 * time.Second

func syncTick() tea.Cmd { return tea.Tick(syncEvery, func(time.Time) tea.Msg { return syncMsg{} }) }

// startSync takes the first look at the Sync, before the first frame.
func (p *program) startSync() {}

// checkSync looks for a Running Sync and reloads when one has ended.
func (p *program) checkSync() {}
