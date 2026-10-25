package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	stdsync "sync"
	"time"

	"github.com/charmbracelet/colorprofile"
	"github.com/tspotts/helium-hellbender/internal/model"
	"github.com/tspotts/helium-hellbender/internal/syncer"
)

const progressBarWidth = 24

// syncProgress draws a foreground Sync on a terminal: one line per Scope as
// it finishes, with a bar pinned underneath that shows the elapsed time. The
// bar is redrawn by tick as well as by Scope events, so it keeps counting
// while a slow Source is still fetching.
type syncProgress struct {
	mu      stdsync.Mutex
	w       io.Writer
	now     func() time.Time
	start   time.Time
	planned int
	done    int
	// paint writes full colour; it is downsampled to w's profile, so the
	// styles honour NO_COLOR and drop to plain text when w is not a colour
	// terminal.
	profile colorprofile.Profile
}

// The SGR parameters of the styles the progress uses.
const (
	sgrOK      = "32"
	sgrPartial = "33"
	sgrFailed  = "31"
	sgrFill    = "36"
	sgrDim     = "2"
)

func newSyncProgress(w io.Writer, now func() time.Time) *syncProgress {
	return &syncProgress{w: w, now: now, start: now(), profile: colorprofile.Detect(w, os.Environ())}
}

// paint renders text in the SGR style sgr, downsampled to the writer's colour
// profile. An empty text still carries the escapes.
func (p *syncProgress) paint(sgr, text string) string {
	var b strings.Builder
	(&colorprofile.Writer{Forward: &b, Profile: p.profile}).WriteString("\x1b[" + sgr + "m" + text + "\x1b[m")
	return b.String()
}

func (p *syncProgress) update(ev model.Progress) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.planned += ev.Planned
	if ev.Scope.Scope != "" {
		p.done++
		p.clearBar()
		mark, note := p.paint(sgrOK, "✓"), fmt.Sprintf("%d hosts", len(ev.Scope.Observations))
		switch ev.Scope.Status {
		case model.StatusFailed:
			mark, note = p.paint(sgrFailed, "✗"), ev.Scope.Err
		case model.StatusPartial:
			mark, note = p.paint(sgrPartial, "!"), ev.Scope.Err
		}
		fmt.Fprintf(p.w, "%s %-10s %-20s %s\n", mark, ev.Source, ev.Scope.Scope, p.paint(sgrDim, note))
	}
	p.drawBar()
}

// tick redraws the bar with the current elapsed time.
func (p *syncProgress) tick() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.drawBar()
}

// finish removes the bar so the report lines follow the log.
func (p *syncProgress) finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clearBar()
}

func (p *syncProgress) clearBar() { fmt.Fprint(p.w, "\r\x1b[K") }

func (p *syncProgress) drawBar() {
	total := max(p.planned, p.done, 1)
	n := progressBarWidth * p.done / total
	fmt.Fprintf(p.w, "\r\x1b[K%s%s %3d%%  %d/%d  %s",
		p.paint(sgrFill, strings.Repeat("█", n)), p.paint(sgrDim, strings.Repeat("░", progressBarWidth-n)),
		100*p.done/total, p.done, total, syncer.FormatDuration(p.now().Sub(p.start)))
}
