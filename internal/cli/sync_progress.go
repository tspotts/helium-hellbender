package cli

import (
	"fmt"
	"io"
	"strings"
	stdsync "sync"
	"time"

	"github.com/charmbracelet/lipgloss"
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
	// Styles come from a renderer bound to w, so they honour NO_COLOR and
	// drop to plain text when w is not a colour terminal.
	ok, partial, failed, dim, fill lipgloss.Style
}

func newSyncProgress(w io.Writer, now func() time.Time) *syncProgress {
	r := lipgloss.NewRenderer(w)
	fg := func(c string) lipgloss.Style { return r.NewStyle().Foreground(lipgloss.Color(c)) }
	return &syncProgress{
		w: w, now: now, start: now(), ok: fg("2"), partial: fg("3"), failed: fg("1"), fill: fg("6"),
		dim: r.NewStyle().Faint(true),
	}
}

func (p *syncProgress) update(ev model.Progress) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.planned += ev.Planned
	if ev.Scope.Scope != "" {
		p.done++
		p.clearBar()
		mark, note := p.ok.Render("✓"), fmt.Sprintf("%d hosts", len(ev.Scope.Observations))
		switch ev.Scope.Status {
		case model.StatusFailed:
			mark, note = p.failed.Render("✗"), ev.Scope.Err
		case model.StatusPartial:
			mark, note = p.partial.Render("!"), ev.Scope.Err
		}
		fmt.Fprintf(p.w, "%s %-10s %-20s %s\n", mark, ev.Source, ev.Scope.Scope, p.dim.Render(note))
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
		p.fill.Render(strings.Repeat("█", n)), p.dim.Render(strings.Repeat("░", progressBarWidth-n)),
		100*p.done/total, p.done, total, syncer.FormatDuration(p.now().Sub(p.start)))
}
