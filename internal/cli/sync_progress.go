package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/tspotts/helium-hellbender/internal/model"
)

const progressBarWidth = 24

// syncProgress draws a foreground Sync on a terminal: one line per Scope as
// it finishes, with a bar pinned underneath. Its callers serialize calls.
type syncProgress struct {
	w       io.Writer
	planned int
	done    int
	// Styles come from a renderer bound to w, so they honour NO_COLOR and
	// drop to plain text when w is not a colour terminal.
	ok, partial, failed, dim, fill lipgloss.Style
}

func newSyncProgress(w io.Writer) *syncProgress {
	r := lipgloss.NewRenderer(w)
	fg := func(c string) lipgloss.Style { return r.NewStyle().Foreground(lipgloss.Color(c)) }
	return &syncProgress{
		w: w, ok: fg("2"), partial: fg("3"), failed: fg("1"), fill: fg("6"),
		dim: r.NewStyle().Faint(true),
	}
}

func (p *syncProgress) update(ev model.Progress) {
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

// finish removes the bar so the report lines follow the log.
func (p *syncProgress) finish() { p.clearBar() }

func (p *syncProgress) clearBar() { fmt.Fprint(p.w, "\r\x1b[K") }

func (p *syncProgress) drawBar() {
	total := max(p.planned, p.done, 1)
	n := progressBarWidth * p.done / total
	fmt.Fprintf(p.w, "\r\x1b[K%s%s %3d%%  %d/%d",
		p.fill.Render(strings.Repeat("█", n)), p.dim.Render(strings.Repeat("░", progressBarWidth-n)),
		100*p.done/total, p.done, total)
}
