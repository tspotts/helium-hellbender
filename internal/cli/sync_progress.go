package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
	stdsync "sync"
	"time"

	"charm.land/lipgloss/v2"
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
	// Render emits full colour; paint downsamples it to w's profile, so the
	// styles honour NO_COLOR and drop to plain text when w is not a colour
	// terminal.
	profile                        colorprofile.Profile
	ok, partial, failed, dim, fill lipgloss.Style
}

func newSyncProgress(w io.Writer, now func() time.Time) *syncProgress {
	fg := func(c string) lipgloss.Style { return lipgloss.NewStyle().Foreground(lipgloss.Color(c)) }
	return &syncProgress{
		w: w, now: now, start: now(), profile: colorprofile.Detect(w, os.Environ()),
		ok: fg("2"), partial: fg("3"), failed: fg("1"), fill: fg("6"),
		dim: lipgloss.NewStyle().Faint(true),
	}
}

// paint renders text in style st, downsampled to the writer's colour profile.
func (p *syncProgress) paint(st lipgloss.Style, text string) string {
	var b strings.Builder
	(&colorprofile.Writer{Forward: &b, Profile: p.profile}).WriteString(st.Render(text))
	return b.String()
}

func (p *syncProgress) update(ev model.Progress) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.planned += ev.Planned
	if ev.Scope.Scope != "" {
		p.done++
		p.clearBar()
		mark, note := p.paint(p.ok, "✓"), fmt.Sprintf("%d hosts", len(ev.Scope.Observations))
		switch ev.Scope.Status {
		case model.StatusFailed:
			mark, note = p.paint(p.failed, "✗"), ev.Scope.Err
		case model.StatusPartial:
			mark, note = p.paint(p.partial, "!"), ev.Scope.Err
		}
		fmt.Fprintf(p.w, "%s %-10s %-20s %s\n", mark, ev.Source, ev.Scope.Scope, p.paint(p.dim, note))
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
		p.paint(p.fill, strings.Repeat("█", n)), p.paint(p.dim, strings.Repeat("░", progressBarWidth-n)),
		100*p.done/total, p.done, total, syncer.FormatDuration(p.now().Sub(p.start)))
}
